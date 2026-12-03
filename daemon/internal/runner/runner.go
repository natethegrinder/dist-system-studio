package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"distsys.studio/daemon/internal/tracer"
)

// RunOptions configures a sandboxed `go test` execution.
type RunOptions struct {
	WorkDir       string
	Race          bool
	TestFilter    string
	Timeout       time.Duration
	SimDropRate   float64
	SimDelayMs    int
	SimPartition  string
	OnLog         func(line string)
	OnTrace       func(ev tracer.TraceEvent)
	OnTestStatus  func(st tracer.TestStatusEvent)
}

// RunResult summarizes a completed or timed-out test execution.
type RunResult struct {
	Passed       bool          `json:"passed"`
	ExitCode     int           `json:"exitCode"`
	TimedOut     bool          `json:"timedOut"`
	RaceDetected bool          `json:"raceDetected"`
	DurationMs   int64         `json:"durationMs"`
	TraceCount   int           `json:"traceCount"`
	RawOutput    string        `json:"rawOutput"`
	Duration     time.Duration `json:"-"`
}

// ResolveGoBinary finds the installed `go` executable across standard macOS/Unix paths.
func ResolveGoBinary() (string, error) {
	if p, err := exec.LookPath("go"); err == nil {
		return p, nil
	}
	candidates := []string{
		"/opt/homebrew/bin/go",
		"/usr/local/go/bin/go",
		"/usr/local/bin/go",
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("go toolchain binary not found on PATH or standard locations")
}

// GoVersion returns `go version` output for health diagnostics.
func GoVersion() string {
	bin, err := ResolveGoBinary()
	if err != nil {
		return "unavailable"
	}
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// Execute runs `go test -v` in an isolated Unix process group so timeouts or
// canceled WebSockets cleanly terminate all child test processes and goroutines.
func Execute(parentCtx context.Context, opts RunOptions) (RunResult, error) {
	goBin, err := ResolveGoBinary()
	if err != nil {
		return RunResult{}, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	if timeout > 90*time.Second {
		timeout = 90 * time.Second
	}

	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	args := []string{"test", "-mod=mod", "-v", "-count=1"}
	if opts.Race {
		args = append(args, "-race")
	}
	if f := strings.TrimSpace(opts.TestFilter); f != "" {
		args = append(args, "-run", f)
	}
	args = append(args, "./...")

	cmd := exec.Command(goBin, args...)
	cmd.Dir = opts.WorkDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	env := os.Environ()
	env = append(env,
		fmt.Sprintf("PATH=/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin:%s", os.Getenv("PATH")),
		fmt.Sprintf("SIM_DROP_RATE=%.4f", opts.SimDropRate),
		fmt.Sprintf("SIM_DELAY_MS=%d", opts.SimDelayMs),
		fmt.Sprintf("SIM_PARTITION=%s", opts.SimPartition),
	)
	if opts.Race {
		env = append(env, "CGO_ENABLED=1")
	}
	cmd.Env = env

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	start := time.Now()
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return RunResult{}, fmt.Errorf("start go test: %w", err)
	}

	// Ensure process group is killed if context expires before cmd.Wait returns.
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

	var (
		logBuf       strings.Builder
		traceCount   int
		raceDetected bool
		scanWg       sync.WaitGroup
	)

	scanWg.Add(1)
	go func() {
		defer scanWg.Done()
		scanner := bufio.NewScanner(pr)
		buf := make([]byte, 64*1024)
		scanner.Buffer(buf, 2*1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			parsed := tracer.ParseLine(line)
			if parsed.IsTrace && parsed.Trace != nil {
				traceCount++
				if opts.OnTrace != nil {
					opts.OnTrace(*parsed.Trace)
				}
				continue
			}
			if parsed.RaceDetected {
				raceDetected = true
			}
			if parsed.TestStatus != nil && opts.OnTestStatus != nil {
				opts.OnTestStatus(*parsed.TestStatus)
			}
			logBuf.WriteString(parsed.DisplayLine)
			logBuf.WriteByte('\n')
			if opts.OnLog != nil {
				opts.OnLog(parsed.DisplayLine)
			}
		}
	}()

	waitErr := cmd.Wait()
	close(doneWait)
	_ = pw.Close()
	scanWg.Wait()
	_ = pr.Close()

	dur := time.Since(start)
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	if timedOut {
		msg := fmt.Sprintf("\n[TIMEOUT] Execution exceeded %s — terminated process group cleanly.", timeout)
		logBuf.WriteString(msg + "\n")
		if opts.OnLog != nil {
			opts.OnLog(msg)
		}
	}

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	passed := waitErr == nil && !timedOut && !raceDetected
	return RunResult{
		Passed:       passed,
		ExitCode:     exitCode,
		TimedOut:     timedOut,
		RaceDetected: raceDetected,
		DurationMs:   dur.Milliseconds(),
		TraceCount:   traceCount,
		RawOutput:    logBuf.String(),
		Duration:     dur,
	}, nil
}
