package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store manages local SQLite persistence for DistSys Studio.
type Store struct {
	db   *sql.DB
	path string
}

// LessonProgress tracks completion, quiz score, and last-visited tab per lesson.
type LessonProgress struct {
	LessonID      string `json:"lessonId"`
	PhaseID       string `json:"phaseId"`
	Completed     bool   `json:"completed"`
	QuizScore     int    `json:"quizScore"`
	QuizTotal     int    `json:"quizTotal"`
	LastTab       string `json:"lastTab"`
	LastVisitedAt string `json:"lastVisitedAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// LessonNote stores user study and troubleshooting notes per lesson.
type LessonNote struct {
	LessonID  string `json:"lessonId"`
	Content   string `json:"content"`
	UpdatedAt string `json:"updatedAt"`
}

// WorkspaceSnapshot stores a named checkpoint of a user's mini-lab code.
type WorkspaceSnapshot struct {
	ID        int64             `json:"id"`
	LabID     string            `json:"labId"`
	Label     string            `json:"label"`
	Files     map[string]string `json:"files"`
	CreatedAt string            `json:"createdAt"`
}

// TestRunRecord records execution history for a mini-lab test run.
type TestRunRecord struct {
	ID            int64   `json:"id"`
	LabID         string  `json:"labId"`
	Passed        bool    `json:"passed"`
	RaceEnabled   bool    `json:"raceEnabled"`
	DropRate      float64 `json:"dropRate"`
	DelayMs       int     `json:"delayMs"`
	PartitionSpec string  `json:"partitionSpec"`
	DurationMs    int64   `json:"durationMs"`
	TraceCount    int     `json:"traceCount"`
	Output        string  `json:"output,omitempty"`
	CreatedAt     string  `json:"createdAt"`
}

// AgySession represents a user AI-Mode session backed by a resumable local `agy` conversation_id.
type AgySession struct {
	ID                string `json:"id"`
	Agent             string `json:"agent"`
	AgyConversationID string `json:"agyConversationId"`
	Title             string `json:"title"`
	LessonID          string `json:"lessonId"`
	Model             string `json:"model"`
	Effort            string `json:"effort"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

// AgyMessage stores one user or assistant turn inside an AgySession.
type AgyMessage struct {
	ID          int64  `json:"id"`
	SessionID   string `json:"sessionId"`
	Role        string `json:"role"` // "user" | "assistant"
	Content     string `json:"content"`
	ToolsJSON   string `json:"toolsJson,omitempty"`
	DurationMs  int64  `json:"durationMs,omitempty"`
	TokensTotal int    `json:"tokensTotal,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

// Open initializes the SQLite database at dbPath and runs schema migrations.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)

	s := &Store{db: conn, path: dbPath}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

// Path returns the filesystem path of the SQLite database.
func (s *Store) Path() string {
	return s.path
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`CREATE TABLE IF NOT EXISTS lesson_progress (
			lesson_id TEXT PRIMARY KEY,
			phase_id TEXT NOT NULL,
			completed INTEGER NOT NULL DEFAULT 0,
			quiz_score INTEGER NOT NULL DEFAULT 0,
			quiz_total INTEGER NOT NULL DEFAULT 0,
			last_tab TEXT NOT NULL DEFAULT 'concept',
			last_visited_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS lesson_notes (
			lesson_id TEXT PRIMARY KEY,
			content TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS workspace_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			lab_id TEXT NOT NULL,
			label TEXT NOT NULL,
			files_json TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_snapshots_lab ON workspace_snapshots(lab_id, id DESC);`,
		`CREATE TABLE IF NOT EXISTS test_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			lab_id TEXT NOT NULL,
			passed INTEGER NOT NULL DEFAULT 0,
			race_enabled INTEGER NOT NULL DEFAULT 0,
			drop_rate REAL NOT NULL DEFAULT 0,
			delay_ms INTEGER NOT NULL DEFAULT 0,
			partition_spec TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			trace_count INTEGER NOT NULL DEFAULT 0,
			output TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_test_runs_lab ON test_runs(lab_id, id DESC);`,
		`CREATE TABLE IF NOT EXISTS agy_sessions (
			id TEXT PRIMARY KEY,
			agent TEXT NOT NULL DEFAULT 'agy',
			agy_conversation_id TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			lesson_id TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			effort TEXT NOT NULL DEFAULT 'medium',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_agy_sessions_updated ON agy_sessions(updated_at DESC);`,
		`CREATE TABLE IF NOT EXISTS agy_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL,
			role TEXT NOT NULL,
			content TEXT NOT NULL,
			tools_json TEXT NOT NULL DEFAULT '[]',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			tokens_total INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_agy_messages_session ON agy_messages(session_id, id ASC);`,
	}

	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate query failed: %w", err)
		}
	}
	// Existing installations predate the agent selector.
	var hasAgent bool
	rows, err := s.db.Query(`PRAGMA table_info(agy_sessions)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var def sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &def, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "agent" {
			hasAgent = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !hasAgent {
		if _, err := s.db.Exec(`ALTER TABLE agy_sessions ADD COLUMN agent TEXT NOT NULL DEFAULT 'agy'`); err != nil {
			return err
		}
	}
	return nil
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// ListProgress returns all recorded LessonProgress entries plus the most recently visited lesson.
func (s *Store) ListProgress() ([]LessonProgress, *LessonProgress, error) {
	rows, err := s.db.Query(`
		SELECT lesson_id, phase_id, completed, quiz_score, quiz_total, last_tab, last_visited_at, updated_at
		FROM lesson_progress
		ORDER BY last_visited_at DESC
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var list []LessonProgress
	for rows.Next() {
		var p LessonProgress
		var comp int
		if err := rows.Scan(&p.LessonID, &p.PhaseID, &comp, &p.QuizScore, &p.QuizTotal, &p.LastTab, &p.LastVisitedAt, &p.UpdatedAt); err != nil {
			return nil, nil, err
		}
		p.Completed = comp == 1
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var latest *LessonProgress
	if len(list) > 0 {
		cp := list[0]
		latest = &cp
	}
	return list, latest, nil
}

// UpsertProgress inserts or updates progress for a lesson.
func (s *Store) UpsertProgress(in LessonProgress) (LessonProgress, error) {
	now := nowISO()
	if in.LastTab == "" {
		in.LastTab = "concept"
	}
	comp := 0
	if in.Completed {
		comp = 1
	}
	_, err := s.db.Exec(`
		INSERT INTO lesson_progress (lesson_id, phase_id, completed, quiz_score, quiz_total, last_tab, last_visited_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(lesson_id) DO UPDATE SET
			phase_id = excluded.phase_id,
			completed = excluded.completed,
			quiz_score = CASE WHEN excluded.quiz_total > 0 THEN excluded.quiz_score ELSE lesson_progress.quiz_score END,
			quiz_total = CASE WHEN excluded.quiz_total > 0 THEN excluded.quiz_total ELSE lesson_progress.quiz_total END,
			last_tab = excluded.last_tab,
			last_visited_at = excluded.last_visited_at,
			updated_at = excluded.updated_at
	`, in.LessonID, in.PhaseID, comp, in.QuizScore, in.QuizTotal, in.LastTab, now, now)
	if err != nil {
		return in, err
	}
	in.LastVisitedAt = now
	in.UpdatedAt = now
	return in, nil
}

// GetNote fetches saved markdown notes for a lesson.
func (s *Store) GetNote(lessonID string) (LessonNote, error) {
	var n LessonNote
	n.LessonID = lessonID
	err := s.db.QueryRow(`SELECT content, updated_at FROM lesson_notes WHERE lesson_id = ?`, lessonID).
		Scan(&n.Content, &n.UpdatedAt)
	if err == sql.ErrNoRows {
		return n, nil
	}
	return n, err
}

// SaveNote persists markdown notes for a lesson.
func (s *Store) SaveNote(lessonID, content string) (LessonNote, error) {
	now := nowISO()
	_, err := s.db.Exec(`
		INSERT INTO lesson_notes (lesson_id, content, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(lesson_id) DO UPDATE SET content = excluded.content, updated_at = excluded.updated_at
	`, lessonID, content, now)
	return LessonNote{LessonID: lessonID, Content: content, UpdatedAt: now}, err
}

// CreateSnapshot stores a named snapshot of a mini-lab's files.
func (s *Store) CreateSnapshot(labID, label string, files map[string]string) (WorkspaceSnapshot, error) {
	now := nowISO()
	if label == "" {
		label = "Checkpoint " + time.Now().Format("15:04:05")
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	res, err := s.db.Exec(`
		INSERT INTO workspace_snapshots (lab_id, label, files_json, created_at)
		VALUES (?, ?, ?, ?)
	`, labID, label, string(raw), now)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	id, _ := res.LastInsertId()
	return WorkspaceSnapshot{
		ID:        id,
		LabID:     labID,
		Label:     label,
		Files:     files,
		CreatedAt: now,
	}, nil
}

// ListSnapshots returns saved snapshots for a lab (newest first).
func (s *Store) ListSnapshots(labID string) ([]WorkspaceSnapshot, error) {
	rows, err := s.db.Query(`
		SELECT id, lab_id, label, files_json, created_at
		FROM workspace_snapshots
		WHERE lab_id = ?
		ORDER BY id DESC
		LIMIT 20
	`, labID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WorkspaceSnapshot
	for rows.Next() {
		var snap WorkspaceSnapshot
		var raw string
		if err := rows.Scan(&snap.ID, &snap.LabID, &snap.Label, &raw, &snap.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &snap.Files)
		out = append(out, snap)
	}
	return out, rows.Err()
}

// RecordTestRun saves a mini-lab execution summary and returns the saved record.
func (s *Store) RecordTestRun(rec TestRunRecord) (TestRunRecord, error) {
	now := nowISO()
	passed := 0
	if rec.Passed {
		passed = 1
	}
	race := 0
	if rec.RaceEnabled {
		race = 1
	}
	if len(rec.Output) > 64000 {
		rec.Output = rec.Output[:64000] + "\n...[truncated]"
	}
	res, err := s.db.Exec(`
		INSERT INTO test_runs (lab_id, passed, race_enabled, drop_rate, delay_ms, partition_spec, duration_ms, trace_count, output, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.LabID, passed, race, rec.DropRate, rec.DelayMs, rec.PartitionSpec, rec.DurationMs, rec.TraceCount, rec.Output, now)
	if err != nil {
		return rec, err
	}
	rec.ID, _ = res.LastInsertId()
	rec.CreatedAt = now
	return rec, nil
}

// ListTestRuns returns recent test runs for a lab (or across all labs if labID == "").
func (s *Store) ListTestRuns(labID string, limit int) ([]TestRunRecord, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	var (
		rows *sql.Rows
		err  error
	)
	if labID != "" {
		rows, err = s.db.Query(`
			SELECT id, lab_id, passed, race_enabled, drop_rate, delay_ms, partition_spec, duration_ms, trace_count, created_at
			FROM test_runs
			WHERE lab_id = ?
			ORDER BY id DESC
			LIMIT ?
		`, labID, limit)
	} else {
		rows, err = s.db.Query(`
			SELECT id, lab_id, passed, race_enabled, drop_rate, delay_ms, partition_spec, duration_ms, trace_count, created_at
			FROM test_runs
			ORDER BY id DESC
			LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TestRunRecord
	for rows.Next() {
		var r TestRunRecord
		var p, rc int
		if err := rows.Scan(&r.ID, &r.LabID, &p, &rc, &r.DropRate, &r.DelayMs, &r.PartitionSpec, &r.DurationMs, &r.TraceCount, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Passed = p == 1
		r.RaceEnabled = rc == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateAgySession creates a new persisted AI-Mode session in SQLite.
func (s *Store) CreateAgySession(id, title, lessonID, model, effort string) (AgySession, error) {
	return s.CreateAgentSession(id, "agy", title, lessonID, model, effort)
}

func (s *Store) CreateAgentSession(id, agent, title, lessonID, model, effort string) (AgySession, error) {
	if agent != "agy" && agent != "codex" {
		return AgySession{}, fmt.Errorf("unsupported agent %q", agent)
	}
	now := nowISO()
	if title == "" {
		title = "Session " + time.Now().Format("15:04")
	}
	if effort == "" {
		effort = "medium"
	}
	sess := AgySession{
		ID:        id,
		Agent:     agent,
		Title:     title,
		LessonID:  lessonID,
		Model:     model,
		Effort:    effort,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.db.Exec(`
		INSERT INTO agy_sessions (id, agent, agy_conversation_id, title, lesson_id, model, effort, created_at, updated_at)
		VALUES (?, ?, '', ?, ?, ?, ?, ?, ?)
	`, sess.ID, agent, sess.Title, sess.LessonID, sess.Model, sess.Effort, now, now)
	return sess, err
}

// ListAgySessions returns saved AI-Mode sessions ordered by most recently updated.
func (s *Store) ListAgySessions(lessonID string) ([]AgySession, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if lessonID != "" {
		rows, err = s.db.Query(`
			SELECT id, agent, agy_conversation_id, title, lesson_id, model, effort, created_at, updated_at
			FROM agy_sessions
			WHERE lesson_id = ? OR lesson_id = ''
			ORDER BY updated_at DESC
			LIMIT 40
		`, lessonID)
	} else {
		rows, err = s.db.Query(`
			SELECT id, agent, agy_conversation_id, title, lesson_id, model, effort, created_at, updated_at
			FROM agy_sessions
			ORDER BY updated_at DESC
			LIMIT 40
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AgySession
	for rows.Next() {
		var item AgySession
		if err := rows.Scan(&item.ID, &item.Agent, &item.AgyConversationID, &item.Title, &item.LessonID, &item.Model, &item.Effort, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetAgySession fetches a single session and its full message history.
func (s *Store) GetAgySession(sessionID string) (AgySession, []AgyMessage, error) {
	var sess AgySession
	err := s.db.QueryRow(`
		SELECT id, agent, agy_conversation_id, title, lesson_id, model, effort, created_at, updated_at
		FROM agy_sessions WHERE id = ?
	`, sessionID).Scan(&sess.ID, &sess.Agent, &sess.AgyConversationID, &sess.Title, &sess.LessonID, &sess.Model, &sess.Effort, &sess.CreatedAt, &sess.UpdatedAt)
	if err != nil {
		return sess, nil, err
	}

	rows, err := s.db.Query(`
		SELECT id, session_id, role, content, tools_json, duration_ms, tokens_total, created_at
		FROM agy_messages
		WHERE session_id = ?
		ORDER BY id ASC
	`, sessionID)
	if err != nil {
		return sess, nil, err
	}
	defer rows.Close()

	var msgs []AgyMessage
	for rows.Next() {
		var m AgyMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ToolsJSON, &m.DurationMs, &m.TokensTotal, &m.CreatedAt); err != nil {
			return sess, nil, err
		}
		msgs = append(msgs, m)
	}
	return sess, msgs, rows.Err()
}

// UpdateAgySessionMeta updates the linked `agy` conversation_id, model, effort, or title.
func (s *Store) UpdateAgySessionMeta(sessionID, agyConvID, model, effort string) error {
	now := nowISO()
	_, err := s.db.Exec(`
		UPDATE agy_sessions
		SET agy_conversation_id = CASE WHEN ? != '' THEN ? ELSE agy_conversation_id END,
		    model = CASE WHEN ? != '' THEN ? ELSE model END,
		    effort = CASE WHEN ? != '' THEN ? ELSE effort END,
		    updated_at = ?
		WHERE id = ?
	`, agyConvID, agyConvID, model, model, effort, effort, now, sessionID)
	return err
}

// AppendAgyMessage stores a user or assistant message and bumps session updated_at.
func (s *Store) AppendAgyMessage(msg AgyMessage) (AgyMessage, error) {
	now := nowISO()
	if msg.ToolsJSON == "" {
		msg.ToolsJSON = "[]"
	}
	res, err := s.db.Exec(`
		INSERT INTO agy_messages (session_id, role, content, tools_json, duration_ms, tokens_total, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, msg.SessionID, msg.Role, msg.Content, msg.ToolsJSON, msg.DurationMs, msg.TokensTotal, now)
	if err != nil {
		return msg, err
	}
	msg.ID, _ = res.LastInsertId()
	msg.CreatedAt = now
	_, _ = s.db.Exec(`UPDATE agy_sessions SET updated_at = ? WHERE id = ?`, now, msg.SessionID)
	return msg, nil
}

// DeleteAgySession removes a session and all of its messages from SQLite.
func (s *Store) DeleteAgySession(sessionID string) error {
	_, _ = s.db.Exec(`DELETE FROM agy_messages WHERE session_id = ?`, sessionID)
	_, err := s.db.Exec(`DELETE FROM agy_sessions WHERE id = ?`, sessionID)
	return err
}
