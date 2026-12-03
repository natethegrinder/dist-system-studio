package agy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStreamJSONDeduplicatesActiveAndDone(t *testing.T) {
	ndjson := strings.Join([]string{
		`{"event":"init","conversation_id":"conv-123","init":{"cwd":"/tmp"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-123","step_index":1,"state":"DONE","step_type":"tool","tool_name":"read_file"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-123","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"Raft guarantees "}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-123","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"Election Safety."}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-123","step_index":2,"state":"DONE","step_type":"agent_response","text_delta":"Raft guarantees Election Safety."}}`,
		`{"event":"result","result":{"conversation_id":"conv-123","status":"SUCCESS","response":"Raft guarantees Election Safety.","duration_seconds":1.5,"usage":{"total_tokens":420}}}`,
	}, "\n")

	var initID string
	var deltas strings.Builder
	var tools []ToolEvent

	res := parseStreamJSON(strings.NewReader(ndjson), StreamOptions{
		OnInit:  func(id string) { initID = id },
		OnDelta: func(d string) { deltas.WriteString(d) },
		OnTool:  func(ev ToolEvent) { tools = append(tools, ev) },
	})

	if initID != "conv-123" || res.AgyConversationID != "conv-123" {
		t.Fatalf("expected conv-123, got init=%q res=%q", initID, res.AgyConversationID)
	}
	if deltas.String() != "Raft guarantees Election Safety." {
		t.Fatalf("unexpected concatenated deltas: %q", deltas.String())
	}
	if len(tools) != 1 || tools[0].ToolName != "read_file" {
		t.Fatalf("expected 1 read_file tool event, got %+v", tools)
	}
	if res.TotalTokens != 420 || res.DurationMs != 1500 {
		t.Fatalf("unexpected usage/duration: %+v", res)
	}
}

func TestStreamPromptSessionResumptionWithMockBinary(t *testing.T) {
	tmp := t.TempDir()
	mockBin := filepath.Join(tmp, "mock-agy")
	script := `#!/bin/sh
echo '{"event":"init","conversation_id":"session-abc"}'
echo "{\"event\":\"step_update\",\"step_update\":{\"conversation_id\":\"session-abc\",\"step_index\":1,\"state\":\"DONE\",\"step_type\":\"agent_response\",\"text_delta\":\"Args: $*\"}}"
echo "{\"event\":\"result\",\"result\":{\"conversation_id\":\"session-abc\",\"status\":\"SUCCESS\",\"response\":\"Args: $*\",\"duration_seconds\":0.2,\"usage\":{\"total_tokens\":55}}}"
`
	if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	b := NewBridgeWithBinary(mockBin)
	res, err := b.StreamPrompt(context.Background(), StreamOptions{
		Prompt:            "Explain Figure 8",
		AgyConversationID: "session-abc",
		Model:             "flash",
		Effort:            "medium",
	})
	if err != nil {
		t.Fatalf("StreamPrompt failed: %v", err)
	}
	if res.AgyConversationID != "session-abc" {
		t.Fatalf("expected session-abc, got %q", res.AgyConversationID)
	}
	if !strings.Contains(res.Response, "--conversation session-abc") {
		t.Fatalf("expected --conversation flag passed to agy, got %q", res.Response)
	}
}
