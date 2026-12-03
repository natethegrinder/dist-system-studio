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
