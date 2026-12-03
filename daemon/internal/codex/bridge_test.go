package codex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamPromptAndResume(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "mock-codex")
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("MOCK_ARGS_FILE", argsFile)
	script := `#!/bin/sh
printf '%s\n' "$*" > "$MOCK_ARGS_FILE"
echo '{"type":"thread.started","thread_id":"thread-123"}'
echo '{"type":"item.started","item":{"type":"command_execution","command":"pwd"}}'
echo '{"type":"item.completed","item":{"type":"command_execution","command":"pwd"}}'
echo '{"type":"item.completed","item":{"type":"agent_message","text":"CODEX_OK"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":8,"output_tokens":2}}'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := NewBridgeWithBinary(bin)
	var initID, output string
	res, err := b.StreamPrompt(context.Background(), StreamOptions{
		Prompt: "Say CODEX_OK", ConversationID: "thread-123", WorkDir: t.TempDir(),
		Effort: "low", OnInit: func(id string) { initID = id }, OnDelta: func(s string) { output += s },
	})
	if err != nil {
		t.Fatal(err)
	}
	if initID != "thread-123" || res.ConversationID != "thread-123" || res.Response != "CODEX_OK" || output != "CODEX_OK" {
		t.Fatalf("unexpected result: %+v, init=%q, output=%q", res, initID, output)
	}
	if res.TotalTokens != 10 || len(res.ToolsUsed) != 1 {
		t.Fatalf("usage or tools missing: %+v", res)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "--sandbox read-only") || !strings.Contains(string(args), "resume thread-123") {
		t.Fatalf("missing sandbox or resume flags: %s", args)
	}
	if _, err := b.StreamPrompt(context.Background(), StreamOptions{Prompt: "hello", Effort: "low;touch /tmp/bad"}); err == nil || !strings.Contains(err.Error(), "invalid reasoning effort") {
		t.Fatalf("expected effort rejection, got %v", err)
	}
}
