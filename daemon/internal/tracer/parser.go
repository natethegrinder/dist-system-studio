package tracer

import (
	"encoding/json"
	"regexp"
	"strings"
)

// TracePrefix matches structured events emitted by curriculum/pkg/simnet.
const TracePrefix = "TRACE_EVENT:"

// TraceEvent represents a structured protocol or message event for Space-Time replay.
type TraceEvent struct {
	Seq     uint64         `json:"seq"`
	TsMs    int64          `json:"ts_ms"`
	Type    string         `json:"type"`
	Src     string         `json:"src,omitempty"`
	Dst     string         `json:"dst,omitempty"`
	RPC     string         `json:"rpc,omitempty"`
	Term    int            `json:"term,omitempty"`
	MsgID   string         `json:"msg_id,omitempty"`
	Status  string         `json:"status,omitempty"`
	Summary string         `json:"summary,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

// TestStatusEvent represents a Go unit test lifecycle transition.
type TestStatusEvent struct {
	TestName string `json:"testName"`
	Status   string `json:"status"` // "running" | "pass" | "fail"
	Duration string `json:"duration,omitempty"`
}

// LineParseResult classifies a single line emitted by `go test -v`.
type LineParseResult struct {
	IsTrace      bool
	Trace        *TraceEvent
	TestStatus   *TestStatusEvent
	RaceDetected bool
	DisplayLine  string
}

var (
	reTestRun  = regexp.MustCompile(`^=== RUN\s+(\S+)`)
	reTestPass = regexp.MustCompile(`^--- PASS:\s+(\S+)\s+\(([^)]+)\)`)
	reTestFail = regexp.MustCompile(`^--- FAIL:\s+(\S+)\s+\(([^)]+)\)`)
)

// ParseLine inspects a stdout/stderr line from `go test` and extracts any
// embedded TRACE_EVENT JSON, test pass/fail status, or race detector warning.
func ParseLine(raw string) LineParseResult {
	trimmed := strings.TrimRight(raw, "\r\n")

	// Handle TRACE_EVENT even if preceded by Go test indentation ("    " or whitespace).
	if idx := strings.Index(trimmed, TracePrefix); idx >= 0 {
		jsonPart := strings.TrimSpace(trimmed[idx+len(TracePrefix):])
		var ev TraceEvent
		if err := json.Unmarshal([]byte(jsonPart), &ev); err == nil && ev.Type != "" {
			return LineParseResult{
				IsTrace: true,
				Trace:   &ev,
			}
		}
	}

	res := LineParseResult{
		DisplayLine: trimmed,
	}

	if strings.Contains(trimmed, "WARNING: DATA RACE") {
		res.RaceDetected = true
	}

	checkLine := strings.TrimSpace(trimmed)
	if m := reTestRun.FindStringSubmatch(checkLine); len(m) == 2 {
		res.TestStatus = &TestStatusEvent{
			TestName: m[1],
			Status:   "running",
		}
	} else if m := reTestPass.FindStringSubmatch(checkLine); len(m) == 3 {
		res.TestStatus = &TestStatusEvent{
			TestName: m[1],
			Status:   "pass",
			Duration: m[2],
		}
	} else if m := reTestFail.FindStringSubmatch(checkLine); len(m) == 3 {
		res.TestStatus = &TestStatusEvent{
			TestName: m[1],
			Status:   "fail",
			Duration: m[2],
		}
	}
	return res
}
