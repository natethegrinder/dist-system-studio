package agy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ModelOption describes an available model reported by `agy models`.
type ModelOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ToolEvent summarizes a tool invocation step emitted during an `agy` turn.
type ToolEvent struct {
	ToolName string `json:"toolName"`
	State    string `json:"state"`
}

// StreamOptions configures a single turn sent to local `agy` within a session.
type StreamOptions struct {
	Prompt            string
	AgyConversationID string
	Model             string
	Effort            string
	WorkDir           string
	Timeout           time.Duration
	OnInit            func(agyConvID string)
	OnDelta           func(textDelta string)
	OnTool            func(ev ToolEvent)
}

// TurnResult holds the completed response and metadata from `agy`.
type TurnResult struct {
	AgyConversationID string      `json:"agyConversationId"`
	Status            string      `json:"status"`
	Response          string      `json:"response"`
	ErrorMessage      string      `json:"error,omitempty"`
	DurationMs        int64       `json:"durationMs"`
	TotalTokens       int         `json:"totalTokens"`
	ToolsUsed         []ToolEvent `json:"toolsUsed"`
}

// Bridge manages local `agy` CLI discovery, model listing, and headless session turns.
type Bridge struct {
	binOverride string
	mu          sync.Mutex
	cachedMods  []ModelOption
	cachedAt    time.Time
}

// NewBridge creates a local `agy` CLI Bridge.
func NewBridge() *Bridge {
	return &Bridge{
		binOverride: strings.TrimSpace(os.Getenv("AGY_BIN")),
	}
}

// NewBridgeWithBinary constructs a Bridge pointing to a specific executable (useful for tests).
func NewBridgeWithBinary(bin string) *Bridge {
	return &Bridge{binOverride: bin}
}

// ResolveBinary locates the `agy` executable on the local machine.
func (b *Bridge) ResolveBinary() (string, error) {
	if b.binOverride != "" {
		if st, err := os.Stat(b.binOverride); err == nil && !st.IsDir() {
			return b.binOverride, nil
		}
		return "", fmt.Errorf("configured AGY_BIN %q not found", b.binOverride)
	}
	if p, err := exec.LookPath("agy"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "agy"),
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("local `agy` binary not found in PATH or ~/.local/bin/agy")
}

// ListModels queries `agy models` and caches the parsed options for 5 minutes.
func (b *Bridge) ListModels(parentCtx context.Context) ([]ModelOption, error) {
	b.mu.Lock()
	if len(b.cachedMods) > 0 && time.Since(b.cachedAt) < 5*time.Minute {
		cp := make([]ModelOption, len(b.cachedMods))
		copy(cp, b.cachedMods)
		b.mu.Unlock()
		return cp, nil
	}
	b.mu.Unlock()

	bin, err := b.ResolveBinary()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "models")
	cmd.Env = sanitizedEnv()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("agy models failed: %w", err)
	}

	var models []ModelOption
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "Fetching") {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 2 {
			models = append(models, ModelOption{
				ID:    strings.TrimSpace(parts[0]),
				Label: strings.TrimSpace(parts[1]),
			})
		} else {
			fields := strings.Fields(line)
			if len(fields) >= 1 {
				models = append(models, ModelOption{ID: fields[0], Label: line})
			}
		}
	}

	b.mu.Lock()
	b.cachedMods = models
	b.cachedAt = time.Now()
	b.mu.Unlock()
	return models, nil
}

// StreamPrompt executes a single prompt turn via `agy -p ... --output-format stream-json`,
// resuming `opts.AgyConversationID` when set so multi-turn session state is preserved by `agy`.
func (b *Bridge) StreamPrompt(parentCtx context.Context, opts StreamOptions) (TurnResult, error) {
	bin, err := b.ResolveBinary()
	if err != nil {
		return TurnResult{}, err
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return TurnResult{}, errors.New("prompt cannot be empty")
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	args := []string{
		"-p", opts.Prompt,
		"--output-format", "stream-json",
		"--sandbox",
	}
	if conv := strings.TrimSpace(opts.AgyConversationID); conv != "" {
		args = append(args, "--conversation", conv)
	}
	if mod := strings.TrimSpace(opts.Model); mod != "" {
		args = append(args, "--model", mod)
	}
	if eff := strings.TrimSpace(opts.Effort); eff != "" {
		args = append(args, "--effort", eff)
	}

	cmd := exec.Command(bin, args...)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = sanitizedEnv()

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return TurnResult{}, err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	start := time.Now()
	if err := cmd.Start(); err != nil {
		return TurnResult{}, fmt.Errorf("start agy: %w", err)
	}

	doneWait := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
		case <-doneWait:
		}
	}()

	res := parseStreamJSON(stdoutPipe, opts)

	waitErr := cmd.Wait()
	close(doneWait)

	if res.DurationMs == 0 {
		res.DurationMs = time.Since(start).Milliseconds()
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return res, fmt.Errorf("agy request timed out after %s", timeout)
	}
	if waitErr != nil && res.Response == "" {
		errTxt := strings.TrimSpace(stderrBuf.String())
		if res.ErrorMessage != "" {
			errTxt = res.ErrorMessage
		}
		if errTxt == "" {
			errTxt = waitErr.Error()
		}
		return res, fmt.Errorf("agy execution failed: %s", errTxt)
	}
	return res, nil
}

type ndjsonEnvelope struct {
	Event          string `json:"event"`
	ConversationID string `json:"conversation_id"`
	StepUpdate     *struct {
		ConversationID string `json:"conversation_id"`
		StepIndex      int    `json:"step_index"`
		State          string `json:"state"`
		StepType       string `json:"step_type"`
		ToolName       string `json:"tool_name"`
		TextDelta      string `json:"text_delta"`
	} `json:"step_update"`
	Result *struct {
		ConversationID  string  `json:"conversation_id"`
		Status          string  `json:"status"`
		Response        string  `json:"response"`
		Error           string  `json:"error"`
		DurationSeconds float64 `json:"duration_seconds"`
		Usage           *struct {
			TotalTokens int `json:"total_tokens"`
		} `json:"usage"`
	} `json:"result"`
}

func parseStreamJSON(r io.Reader, opts StreamOptions) TurnResult {
	var (
		res            TurnResult
		streamedText   strings.Builder
		streamedActive = make(map[int]bool)
		initNotified   bool
	)

	scanner := bufio.NewScanner(r)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var env ndjsonEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}

		switch env.Event {
		case "init":
			if env.ConversationID != "" {
				res.AgyConversationID = env.ConversationID
				if !initNotified && opts.OnInit != nil {
					initNotified = true
					opts.OnInit(env.ConversationID)
				}
			}

		case "step_update":
			su := env.StepUpdate
			if su == nil {
				continue
			}
			if su.ConversationID != "" && res.AgyConversationID == "" {
				res.AgyConversationID = su.ConversationID
				if !initNotified && opts.OnInit != nil {
					initNotified = true
					opts.OnInit(su.ConversationID)
				}
			}
			if su.StepType == "agent_response" && su.TextDelta != "" {
				if su.State == "ACTIVE" {
					streamedActive[su.StepIndex] = true
					streamedText.WriteString(su.TextDelta)
					if opts.OnDelta != nil {
						opts.OnDelta(su.TextDelta)
					}
				} else if su.State == "DONE" && !streamedActive[su.StepIndex] {
					streamedText.WriteString(su.TextDelta)
					if opts.OnDelta != nil {
						opts.OnDelta(su.TextDelta)
					}
				}
			} else if su.StepType == "tool" && su.ToolName != "" {
				tev := ToolEvent{ToolName: su.ToolName, State: su.State}
				if su.State == "DONE" {
					res.ToolsUsed = append(res.ToolsUsed, tev)
				}
				if opts.OnTool != nil {
					opts.OnTool(tev)
				}
			}

		case "result":
			if env.Result != nil {
				if env.Result.ConversationID != "" {
					res.AgyConversationID = env.Result.ConversationID
				}
				res.Status = env.Result.Status
				res.Response = env.Result.Response
				res.ErrorMessage = env.Result.Error
				if env.Result.DurationSeconds > 0 {
					res.DurationMs = int64(env.Result.DurationSeconds * 1000)
				}
				if env.Result.Usage != nil {
					res.TotalTokens = env.Result.Usage.TotalTokens
				}
			}
		}
	}

	if res.Response == "" && streamedText.Len() > 0 {
		res.Response = streamedText.String()
	}
	return res
}

func sanitizedEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		// Strip inherited parent-session ANTIGRAVITY_* vars so user plugin sessions stay isolated.
		if strings.HasPrefix(kv, "ANTIGRAVITY_") {
			continue
		}
		out = append(out, kv)
	}
	home, _ := os.UserHomeDir()
	out = append(out, fmt.Sprintf("PATH=%s/.local/bin:/opt/homebrew/bin:/usr/local/bin:%s", home, os.Getenv("PATH")))
	return out
}
