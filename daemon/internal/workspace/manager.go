package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CourseManifest describes the full Pluralsight-style Phase -> Module -> Lesson tree.
type CourseManifest struct {
	CourseTitle           string          `json:"courseTitle"`
	Subtitle              string          `json:"subtitle"`
	Version               string          `json:"version"`
	EstimatedTotalMinutes int             `json:"estimatedTotalMinutes"`
	Phases                []PhaseManifest `json:"phases"`
}

// PhaseManifest represents one of the 5 curriculum phases.
type PhaseManifest struct {
	ID               string           `json:"id"`
	Number           int              `json:"number"`
	Title            string           `json:"title"`
	ShortTitle       string           `json:"shortTitle"`
	Description      string           `json:"description"`
	EstimatedMinutes int              `json:"estimatedMinutes"`
	Modules          []ModuleManifest `json:"modules"`
}

// ModuleManifest groups lessons within a phase.
type ModuleManifest struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Lessons []LessonSummary `json:"lessons"`
}

// LessonSummary appears in the left-hand Table of Contents sidebar.
type LessonSummary struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	DurationMinutes int    `json:"durationMinutes"`
	IsSummary       bool   `json:"isSummary"`
	SimulatorID     string `json:"simulatorId,omitempty"`
	SimulatorPreset string `json:"simulatorPreset,omitempty"`
	LabID           string `json:"labId,omitempty"`
	PaperRef        string `json:"paperRef,omitempty"`
}

// QuizQuestion represents a Pluralsight-style Skill Check question per lesson.
type QuizQuestion struct {
	ID          string   `json:"id"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	AnswerIndex int      `json:"answerIndex"`
	Explanation string   `json:"explanation"`
}

// BridgeCard summarizes how a lesson's concept maps to a production domain.
type BridgeCard struct {
	Domain       string   `json:"domain"` // "kubernetes" | "llm-inference" | "cloud-storage"
	Title        string   `json:"title"`
	Systems      string   `json:"systems"`
	CoreMapping  string   `json:"coreMapping"`
	KeyTakeaways []string `json:"keyTakeaways"`
}

// ReadingLink points to an authoritative MIT paper, lecture note, or production reference.
type ReadingLink struct {
	Title    string `json:"title"`
	Venue    string `json:"venue,omitempty"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
}

// LessonMeta holds structured JSON metadata stored alongside concept.mdx & bridge.mdx.
type LessonMeta struct {
	Readings    []ReadingLink  `json:"readings"`
	Invariants  []string       `json:"invariants"`
	BridgeCards []BridgeCard   `json:"bridgeCards"`
	Quiz        []QuizQuestion `json:"quiz"`
}

// LessonDetail is returned by GET /api/lessons/{phaseId}/{lessonId}.
type LessonDetail struct {
	PhaseID         string        `json:"phaseId"`
	PhaseTitle      string        `json:"phaseTitle"`
	ModuleTitle     string        `json:"moduleTitle"`
	Summary         LessonSummary `json:"summary"`
	ConceptMDX      string        `json:"conceptMdx"`
	BridgeMDX       string        `json:"bridgeMdx"`
	Meta            LessonMeta    `json:"meta"`
	PrevLessonRoute string        `json:"prevLessonRoute,omitempty"`
	NextLessonRoute string        `json:"nextLessonRoute,omitempty"`
}

// LabTask links a unit test function to a human-readable Pluralsight lab task.
type LabTask struct {
	ID       string `json:"id"`
	TestName string `json:"testName"`
	Title    string `json:"title"`
	Hint     string `json:"hint"`
}

// LabMeta describes a scaffolded Go mini-lab.
type LabMeta struct {
	ID               string    `json:"id"`
	PhaseID          string    `json:"phaseId"`
	LessonID         string    `json:"lessonId"`
	Title            string    `json:"title"`
	Difficulty       string    `json:"difficulty"`
	EstimatedMinutes int       `json:"estimatedMinutes"`
	Description      string    `json:"description"`
	EditableFiles    []string  `json:"editableFiles"`
	ReadOnlyFiles    []string  `json:"readOnlyFiles"`
	Tasks            []LabTask `json:"tasks"`
}

// WorkspaceState represents a student's isolated mini-lab workspace.
type WorkspaceState struct {
	Meta          LabMeta           `json:"meta"`
	WorkspacePath string            `json:"workspacePath"`
	Files         map[string]string `json:"files"`
	ReadOnlyFiles map[string]string `json:"readOnlyFiles"`
}

// Manager coordinates immutable curriculum templates and mutable user workspaces.
type Manager struct {
	curriculumDir string
	workspacesDir string
}

// NewManager creates a workspace Manager anchored at curriculumDir and workspacesDir.
func NewManager(curriculumDir, workspacesDir string) (*Manager, error) {
	absCurr, err := filepath.Abs(curriculumDir)
	if err != nil {
		return nil, err
	}
	absWork, err := filepath.Abs(workspacesDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absWork, 0o755); err != nil {
		return nil, err
	}
	return &Manager{
		curriculumDir: absCurr,
		workspacesDir: absWork,
	}, nil
}

// CurriculumDir returns the absolute path to the immutable curriculum directory.
func (m *Manager) CurriculumDir() string {
	return m.curriculumDir
}

// LoadManifest reads curriculum/manifest.json.
func (m *Manager) LoadManifest() (CourseManifest, error) {
	var manifest CourseManifest
	raw, err := os.ReadFile(filepath.Join(m.curriculumDir, "manifest.json"))
	if err != nil {
		return manifest, fmt.Errorf("read manifest.json: %w", err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return manifest, fmt.Errorf("parse manifest.json: %w", err)
	}
	return manifest, nil
}

type flatLessonNav struct {
	phaseID    string
	phaseTitle string
	modTitle   string
	lesson     LessonSummary
}

// LoadLesson returns the full MDX content, metadata, and prev/next navigation for a lesson.
func (m *Manager) LoadLesson(phaseID, lessonID string) (LessonDetail, error) {
	if !isSafeSlug(phaseID) || !isSafeSlug(lessonID) {
		return LessonDetail{}, errors.New("invalid phase or lesson identifier")
	}
	manifest, err := m.LoadManifest()
	if err != nil {
		return LessonDetail{}, err
	}

	var flat []flatLessonNav
	for _, p := range manifest.Phases {
		for _, mod := range p.Modules {
			for _, les := range mod.Lessons {
				flat = append(flat, flatLessonNav{
					phaseID:    p.ID,
					phaseTitle: p.Title,
					modTitle:   mod.Title,
					lesson:     les,
				})
			}
		}
	}

	targetIdx := -1
	for i, item := range flat {
		if item.phaseID == phaseID && item.lesson.ID == lessonID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return LessonDetail{}, fmt.Errorf("lesson %s/%s not found", phaseID, lessonID)
	}

	lessonDir := filepath.Join(m.curriculumDir, phaseID, "lessons", lessonID)
	conceptBytes, err := os.ReadFile(filepath.Join(lessonDir, "concept.mdx"))
	if err != nil {
		return LessonDetail{}, fmt.Errorf("read concept.mdx: %w", err)
	}
	bridgeBytes, _ := os.ReadFile(filepath.Join(lessonDir, "bridge.mdx"))

	var meta LessonMeta
	if metaBytes, err := os.ReadFile(filepath.Join(lessonDir, "lesson.json")); err == nil {
		_ = json.Unmarshal(metaBytes, &meta)
	}

	cur := flat[targetIdx]
	detail := LessonDetail{
		PhaseID:     cur.phaseID,
		PhaseTitle:  cur.phaseTitle,
		ModuleTitle: cur.modTitle,
		Summary:     cur.lesson,
		ConceptMDX:  string(conceptBytes),
		BridgeMDX:   string(bridgeBytes),
		Meta:        meta,
	}
	if targetIdx > 0 {
		prev := flat[targetIdx-1]
		detail.PrevLessonRoute = fmt.Sprintf("/learn/%s/%s", prev.phaseID, prev.lesson.ID)
	}
	if targetIdx+1 < len(flat) {
		next := flat[targetIdx+1]
		detail.NextLessonRoute = fmt.Sprintf("/learn/%s/%s", next.phaseID, next.lesson.ID)
	}
	return detail, nil
}

// FindLabDir locates curriculum/<phase>/minilabs/<labId> cleanly.
func (m *Manager) FindLabDir(labID string) (string, LabMeta, error) {
	if !isSafeSlug(labID) {
		return "", LabMeta{}, errors.New("invalid lab identifier")
	}
	matches, err := filepath.Glob(filepath.Join(m.curriculumDir, "phase-*", "minilabs", labID, "meta.json"))
	if err != nil || len(matches) == 0 {
		return "", LabMeta{}, fmt.Errorf("mini-lab %q not found", labID)
	}
	metaPath := matches[0]
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return "", LabMeta{}, err
	}
	var meta LabMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return "", LabMeta{}, fmt.Errorf("parse %s: %w", metaPath, err)
	}
	return filepath.Dir(metaPath), meta, nil
}

// EnsureWorkspace initializes daemon/workspaces/<labId> from starter files if not yet created,
// and refreshes go.mod + read-only test files.
func (m *Manager) EnsureWorkspace(labID string) (WorkspaceState, error) {
	labDir, meta, err := m.FindLabDir(labID)
	if err != nil {
		return WorkspaceState{}, err
	}
	wsDir := filepath.Join(m.workspacesDir, labID)
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		return WorkspaceState{}, err
	}

	starterDir := filepath.Join(labDir, "starter")

	// Copy editable files ONLY if missing so user edits are preserved.
	for _, name := range meta.EditableFiles {
		if !isSafeFilename(name) {
			continue
		}
		dst := filepath.Join(wsDir, name)
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			srcBytes, err := os.ReadFile(filepath.Join(starterDir, name))
			if err != nil {
				return WorkspaceState{}, fmt.Errorf("seed starter file %s: %w", name, err)
			}
			if err := os.WriteFile(dst, srcBytes, 0o644); err != nil {
				return WorkspaceState{}, err
			}
		}
	}

	// Always sync authoritative read-only test files and local go.mod.
	if err := m.syncImmutableFiles(starterDir, wsDir, meta); err != nil {
		return WorkspaceState{}, err
	}

	return m.readWorkspaceState(wsDir, meta)
}

func (m *Manager) syncImmutableFiles(starterDir, wsDir string, meta LabMeta) error {
	for _, name := range meta.ReadOnlyFiles {
		if !isSafeFilename(name) {
			continue
		}
		srcBytes, err := os.ReadFile(filepath.Join(starterDir, name))
		if err != nil {
			return fmt.Errorf("sync read-only file %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(wsDir, name), srcBytes, 0o644); err != nil {
			return err
		}
	}

	goMod := fmt.Sprintf("module distsys.studio/workspace/%s\n\ngo 1.24\n\nrequire distsys.studio/curriculum v0.0.0\n\nreplace distsys.studio/curriculum => %s\n",
		meta.ID, m.curriculumDir)
	return os.WriteFile(filepath.Join(wsDir, "go.mod"), []byte(goMod), 0o644)
}

func (m *Manager) readWorkspaceState(wsDir string, meta LabMeta) (WorkspaceState, error) {
	files := make(map[string]string, len(meta.EditableFiles))
	for _, name := range meta.EditableFiles {
		b, err := os.ReadFile(filepath.Join(wsDir, name))
		if err != nil {
			return WorkspaceState{}, err
		}
		files[name] = string(b)
	}
	roFiles := make(map[string]string, len(meta.ReadOnlyFiles))
	for _, name := range meta.ReadOnlyFiles {
		b, err := os.ReadFile(filepath.Join(wsDir, name))
		if err != nil {
			return WorkspaceState{}, err
		}
		roFiles[name] = string(b)
	}
	return WorkspaceState{
		Meta:          meta,
		WorkspacePath: wsDir,
		Files:         files,
		ReadOnlyFiles: roFiles,
	}, nil
}

// SaveFiles writes updated editable Go files into the isolated workspace.
func (m *Manager) SaveFiles(labID string, updates map[string]string) (WorkspaceState, error) {
	state, err := m.EnsureWorkspace(labID)
	if err != nil {
		return WorkspaceState{}, err
	}

	allowed := make(map[string]bool, len(state.Meta.EditableFiles))
	for _, f := range state.Meta.EditableFiles {
		allowed[f] = true
	}

	for name, content := range updates {
		if !isSafeFilename(name) || !allowed[name] {
			return WorkspaceState{}, fmt.Errorf("file %q is not editable in %s", name, labID)
		}
		if err := os.WriteFile(filepath.Join(state.WorkspacePath, name), []byte(content), 0o644); err != nil {
			return WorkspaceState{}, err
		}
	}
	return m.readWorkspaceState(state.WorkspacePath, state.Meta)
}

// ResetWorkspace restores all editable files in daemon/workspaces/<labId> back to starter templates.
func (m *Manager) ResetWorkspace(labID string) (WorkspaceState, error) {
	labDir, meta, err := m.FindLabDir(labID)
	if err != nil {
		return WorkspaceState{}, err
	}
	wsDir := filepath.Join(m.workspacesDir, labID)
	if err := os.RemoveAll(wsDir); err != nil {
		return WorkspaceState{}, err
	}
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		return WorkspaceState{}, err
	}

	starterDir := filepath.Join(labDir, "starter")
	for _, name := range meta.EditableFiles {
		srcBytes, err := os.ReadFile(filepath.Join(starterDir, name))
		if err != nil {
			return WorkspaceState{}, err
		}
		if err := os.WriteFile(filepath.Join(wsDir, name), srcBytes, 0o644); err != nil {
			return WorkspaceState{}, err
		}
	}
	if err := m.syncImmutableFiles(starterDir, wsDir, meta); err != nil {
		return WorkspaceState{}, err
	}
	return m.readWorkspaceState(wsDir, meta)
}

// GetSolutionFiles returns the immutable reference solution files for diffing in Monaco.
func (m *Manager) GetSolutionFiles(labID string) (map[string]string, error) {
	labDir, meta, err := m.FindLabDir(labID)
	if err != nil {
		return nil, err
	}
	solDir := filepath.Join(labDir, "solution")
	out := make(map[string]string, len(meta.EditableFiles))
	for _, name := range meta.EditableFiles {
		b, err := os.ReadFile(filepath.Join(solDir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		out[name] = string(b)
	}
	return out, nil
}

func isSafeSlug(s string) bool {
	if s == "" || strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) {
		return false
	}
	return true
}

func isSafeFilename(s string) bool {
	if !isSafeSlug(s) || !strings.HasSuffix(s, ".go") {
		return false
	}
	return filepath.Base(s) == s
}
