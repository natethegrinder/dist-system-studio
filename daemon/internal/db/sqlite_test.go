package db

import (
	"path/filepath"
	"testing"
)

func TestSQLiteStoreMigrationsAndCRUD(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	defer store.Close()

	_, err = store.UpsertProgress(LessonProgress{
		LessonID:  "01-mapreduce-dataflow",
		PhaseID:   "phase-01-foundations",
		Completed: true,
		QuizScore: 3,
		QuizTotal: 3,
		LastTab:   "playground",
	})
	if err != nil {
		t.Fatalf("UpsertProgress: %v", err)
	}

	items, latest, err := store.ListProgress()
	if err != nil || len(items) != 1 || latest == nil || !latest.Completed {
		t.Fatalf("ListProgress unexpected: err=%v items=%+v latest=%+v", err, items, latest)
	}

	note, err := store.SaveNote("01-mapreduce-dataflow", "Remember straggler backup tasks!")
	if err != nil || note.Content == "" {
		t.Fatalf("SaveNote failed: %v", err)
	}

	snap, err := store.CreateSnapshot("mini-lab-1.1", "Before refactor", map[string]string{"mapreduce.go": "package minilab"})
	if err != nil || snap.ID == 0 {
		t.Fatalf("CreateSnapshot failed: %v", err)
	}
	snaps, err := store.ListSnapshots("mini-lab-1.1")
	if err != nil || len(snaps) != 1 {
		t.Fatalf("ListSnapshots failed: %v %+v", err, snaps)
	}
}

func TestAgySessionLifecycleAndIsolation(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.CreateAgySession("sess-a", "Raft Q&A", "01-raft-leader-election", "", "medium"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateAgySession("sess-b", "Other", "02-raft-log-replication", "", ""); err != nil {
		t.Fatal(err)
	}

	// Link the agy conversation id and ensure empty updates never clobber it.
	if err := store.UpdateAgySessionMeta("sess-a", "conv-123", "flash", "high"); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateAgySessionMeta("sess-a", "", "", ""); err != nil {
		t.Fatal(err)
	}

	for _, m := range []AgyMessage{
		{SessionID: "sess-a", Role: "user", Content: "why figure 8?"},
		{SessionID: "sess-a", Role: "assistant", Content: "because...", TokensTotal: 42},
	} {
		if _, err := store.AppendAgyMessage(m); err != nil {
			t.Fatal(err)
		}
	}

	sess, msgs, err := store.GetAgySession("sess-a")
	if err != nil {
		t.Fatal(err)
	}
	if sess.AgyConversationID != "conv-123" || sess.Model != "flash" || sess.Effort != "high" {
		t.Fatalf("meta not preserved: %+v", sess)
	}
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].TokensTotal != 42 {
		t.Fatalf("unexpected messages: %+v", msgs)
	}

	// Sessions are scoped to their lesson (plus lesson-less global sessions).
	list, err := store.ListAgySessions("01-raft-leader-election")
	if err != nil || len(list) != 1 || list[0].ID != "sess-a" {
		t.Fatalf("lesson scoping failed: %v %+v", err, list)
	}

	// Deleting a session removes its transcript but leaves siblings intact.
	if err := store.DeleteAgySession("sess-a"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.GetAgySession("sess-a"); err == nil {
		t.Fatal("expected deleted session to be gone")
	}
	if _, _, err := store.GetAgySession("sess-b"); err != nil {
		t.Fatalf("sibling session lost: %v", err)
	}
}
