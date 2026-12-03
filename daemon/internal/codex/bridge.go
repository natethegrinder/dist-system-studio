package codex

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
	"syscall"
	"time"
)

type ToolEvent struct {
	ToolName string `json:"toolName"`
	State    string `json:"state"`
}

type StreamOptions struct {
	Prompt         string
	ConversationID string
	Model          string
	Effort         string
	WorkDir        string
	Timeout        time.Duration
	OnInit         func(string)
	OnDelta        func(string)
	OnTool         func(ToolEvent)
}

type TurnResult struct {
	ConversationID string
	Response       string
	DurationMs     int64
	TotalTokens    int
	ToolsUsed      []ToolEvent
}

type Bridge struct{ binOverride string }

func NewBridge() *Bridge                     { return &Bridge{binOverride: strings.TrimSpace(os.Getenv("CODEX_BIN"))} }
func NewBridgeWithBinary(bin string) *Bridge { return &Bridge{binOverride: bin} }

func (b *Bridge) ResolveBinary() (string, error) {
	if b.binOverride != "" {
		st, err := os.Stat(b.binOverride)
		if err != nil || st.IsDir() {
			return "", fmt.Errorf("configured CODEX_BIN %q not found", b.binOverride)
		}
		return b.binOverride, nil
	}
	if p, err := exec.LookPath("codex"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(home, ".local/bin/codex"), "/opt/homebrew/bin/codex", "/usr/local/bin/codex"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("local `codex` binary not found in PATH or CODEX_BIN")
}

func (b *Bridge) StreamPrompt(parent context.Context, opts StreamOptions) (TurnResult, error) {
	bin, err := b.ResolveBinary()
	if err != nil {
		return TurnResult{}, err
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		return TurnResult{}, errors.New("prompt cannot be empty")
	}
	for _, ch := range opts.Effort {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz", ch) {
			return TurnResult{}, errors.New("invalid reasoning effort")
		}
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 180 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, opts.Timeout)
	defer cancel()
	args := []string{"exec", "--json", "--sandbox", "read-only", "--skip-git-repo-check"}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	if opts.Effort != "" {
		args = append(args, "-c", "model_reasoning_effort="+opts.Effort)
	}
	if opts.ConversationID != "" {
		args = append(args, "resume", opts.ConversationID)
	}
	args = append(args, opts.Prompt)
	cmd := exec.Command(bin, args...)
	cmd.Dir = opts.WorkDir
	cmd.Stdin = strings.NewReader("")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return TurnResult{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return TurnResult{}, fmt.Errorf("start codex: %w", err)
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		case <-done:
		}
	}()
	res, parseErr := parseStream(stdout, opts)
	waitErr := cmd.Wait()
	close(done)
	res.DurationMs = time.Since(start).Milliseconds()
	if ctx.Err() != nil {
		return res, fmt.Errorf("codex request stopped: %w", ctx.Err())
	}
	if parseErr != nil {
		return res, parseErr
	}
	if waitErr != nil {
		return res, fmt.Errorf("codex execution failed: %s: %w", strings.TrimSpace(stderr.String()), waitErr)
	}
	if res.Response == "" {
		return res, errors.New("codex returned no answer")
	}
	return res, nil
}

type event struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Item     *struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
		Name    string `json:"name"`
	} `json:"item"`
	Usage *struct {
		Input  int `json:"input_tokens"`
		Output int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func parseStream(r io.Reader, opts StreamOptions) (TurnResult, error) {
	res := TurnResult{ConversationID: opts.ConversationID}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var lastError string
	for scanner.Scan() {
		var ev event
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "thread.started":
			res.ConversationID = ev.ThreadID
			if opts.OnInit != nil {
				opts.OnInit(ev.ThreadID)
			}
		case "item.started", "item.completed":
			if ev.Item == nil {
				continue
			}
			if ev.Item.Type == "agent_message" && ev.Type == "item.completed" {
				res.Response = ev.Item.Text
				if opts.OnDelta != nil {
					opts.OnDelta(ev.Item.Text)
				}
			} else if ev.Item.Type != "agent_message" {
				name := ev.Item.Name
				if name == "" {
					name = ev.Item.Type
				}
				tool := ToolEvent{ToolName: name, State: "ACTIVE"}
				if ev.Type == "item.completed" {
					tool.State = "DONE"
					res.ToolsUsed = append(res.ToolsUsed, tool)
				}
				if opts.OnTool != nil {
					opts.OnTool(tool)
				}
			}
		case "turn.completed":
			if ev.Usage != nil {
				res.TotalTokens = ev.Usage.Input + ev.Usage.Output
			}
		case "turn.failed", "error":
			if ev.Error != nil {
				lastError = ev.Error.Message
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return res, err
	}
	if lastError != "" {
		return res, errors.New(lastError)
	}
	return res, nil
}
