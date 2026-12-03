package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceIsolationResetAndSolutionDiff(t *testing.T) {
	root := t.TempDir()
	curr := filepath.Join(root, "curriculum")
	work := filepath.Join(root, "workspaces")

	labDir := filepath.Join(curr, "phase-01-foundations", "minilabs", "mini-lab-test")
	if err := os.MkdirAll(filepath.Join(labDir, "starter"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(labDir, "solution"), 0o755); err != nil {
		t.Fatal(err)
	}

	meta := `{
		"id": "mini-lab-test",
		"phaseId": "phase-01-foundations",
		"lessonId": "01-test",
		"title": "Test Mini Lab",
		"difficulty": "Intermediate",
		"estimatedMinutes": 20,
		"description": "Test desc",
		"editableFiles": ["worker.go"],
		"readOnlyFiles": ["worker_test.go"],
		"tasks": [{"id":"t1","testName":"TestBasic","title":"Basic","hint":"Hint"}]
	}`
	_ = os.WriteFile(filepath.Join(labDir, "meta.json"), []byte(meta), 0o644)
	_ = os.WriteFile(filepath.Join(labDir, "starter", "worker.go"), []byte("package minilab\n// starter\n"), 0o644)
	_ = os.WriteFile(filepath.Join(labDir, "starter", "worker_test.go"), []byte("package minilab\n// test\n"), 0o644)
	_ = os.WriteFile(filepath.Join(labDir, "solution", "worker.go"), []byte("package minilab\n// solution\n"), 0o644)

	mgr, err := NewManager(curr, work)
	if err != nil {
		t.Fatal(err)
	}

	ws, err := mgr.EnsureWorkspace("mini-lab-test")
	if err != nil {
		t.Fatalf("EnsureWorkspace: %v", err)
	}
	if !strings.Contains(ws.Files["worker.go"], "// starter") {
		t.Fatalf("expected starter code, got %q", ws.Files["worker.go"])
	}

	// Reject writing to read-only test file or path traversal.
	if _, err := mgr.SaveFiles("mini-lab-test", map[string]string{"worker_test.go": "hacked"}); err == nil {
		t.Fatal("expected SaveFiles on read-only file to fail")
	}
	if _, err := mgr.SaveFiles("mini-lab-test", map[string]string{"../evil.go": "hacked"}); err == nil {
		t.Fatal("expected SaveFiles with path traversal to fail")
	}

	// Save valid edit and confirm curriculum starter remains untouched.
	ws2, err := mgr.SaveFiles("mini-lab-test", map[string]string{"worker.go": "package minilab\n// edited by student\n"})
	if err != nil {
		t.Fatalf("SaveFiles valid: %v", err)
	}
	if !strings.Contains(ws2.Files["worker.go"], "edited by student") {
		t.Fatalf("expected updated content")
	}

	sol, err := mgr.GetSolutionFiles("mini-lab-test")
	if err != nil || !strings.Contains(sol["worker.go"], "// solution") {
		t.Fatalf("GetSolutionFiles failed: %v %+v", err, sol)
	}

	// Reset restores starter code cleanly.
	resetWS, err := mgr.ResetWorkspace("mini-lab-test")
	if err != nil {
		t.Fatalf("ResetWorkspace: %v", err)
	}
	if !strings.Contains(resetWS.Files["worker.go"], "// starter") {
		t.Fatalf("expected reset to restore starter code, got %q", resetWS.Files["worker.go"])
	}
}
