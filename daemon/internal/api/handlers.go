package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"distsys.studio/daemon/internal/agy"
	"distsys.studio/daemon/internal/codex"
	"distsys.studio/daemon/internal/db"
	"distsys.studio/daemon/internal/runner"
	"distsys.studio/daemon/internal/tracer"
	"distsys.studio/daemon/internal/workspace"
)

// Server wires HTTP REST endpoints and WebSocket test execution streams.
type Server struct {
	store       *db.Store
	wsMgr       *workspace.Manager
	agyBridge   *agy.Bridge
	codexBridge *codex.Bridge
	upgrader    websocket.Upgrader
	runMu       sync.Mutex // serializes heavy `go test -race` runs cleanly per local machine
}

// NewServer constructs an API Server.
func NewServer(store *db.Store, wsMgr *workspace.Manager) *Server {
	return &Server{
		store:       store,
		wsMgr:       wsMgr,
		agyBridge:   agy.NewBridge(),
		codexBridge: codex.NewBridge(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					return true
				}
				return strings.HasPrefix(origin, "http://localhost:") ||
					strings.HasPrefix(origin, "http://127.0.0.1:")
			},
		},
	}
}

// Handler returns the root http.Handler wrapped with local CORS middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/curriculum", s.handleCurriculum)
	mux.HandleFunc("GET /api/lessons/{phaseId}/{lessonId}", s.handleLessonDetail)

	mux.HandleFunc("GET /api/progress", s.handleGetProgress)
	mux.HandleFunc("POST /api/progress", s.handlePostProgress)

	mux.HandleFunc("GET /api/notes/{lessonId}", s.handleGetNote)
	mux.HandleFunc("PUT /api/notes/{lessonId}", s.handleSaveNote)

	mux.HandleFunc("GET /api/workspace/{labId}", s.handleGetWorkspace)
	mux.HandleFunc("PUT /api/workspace/{labId}", s.handleSaveWorkspace)
	mux.HandleFunc("POST /api/workspace/{labId}/reset", s.handleResetWorkspace)
	mux.HandleFunc("POST /api/workspace/{labId}/snapshot", s.handleCreateSnapshot)
	mux.HandleFunc("GET /api/workspace/{labId}/solution", s.handleGetSolution)

	mux.HandleFunc("GET /api/agy/status", s.handleAgyStatus)
	mux.HandleFunc("GET /api/agents/status", s.handleAgentsStatus)
	mux.HandleFunc("GET /api/agy/sessions", s.handleListAgySessions)
	mux.HandleFunc("POST /api/agy/sessions", s.handleCreateAgySession)
	mux.HandleFunc("GET /api/agy/sessions/{sessionId}", s.handleGetAgySession)
	mux.HandleFunc("DELETE /api/agy/sessions/{sessionId}", s.handleDeleteAgySession)

	mux.HandleFunc("/ws/run/{labId}", s.handleWSRun)
	mux.HandleFunc("/ws/agy/chat/{sessionId}", s.handleWSAgyChat)
	mux.HandleFunc("/ws/agents/chat/{sessionId}", s.handleWSAgyChat)

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"service":        "distsys-studio-daemon",
		"goVersion":      runner.GoVersion(),
		"curriculumRoot": s.wsMgr.CurriculumDir(),
		"dbPath":         s.store.Path(),
		"timestamp":      time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleCurriculum(w http.ResponseWriter, r *http.Request) {
	manifest, err := s.wsMgr.LoadManifest()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	progress, latest, _ := s.store.ListProgress()
	runs, _ := s.store.ListTestRuns("", 20)
	writeJSON(w, http.StatusOK, map[string]any{
		"manifest":       manifest,
		"progress":       progress,
		"lastVisited":    latest,
		"recentTestRuns": runs,
	})
}

func (s *Server) handleLessonDetail(w http.ResponseWriter, r *http.Request) {
	phaseID := r.PathValue("phaseId")
	lessonID := r.PathValue("lessonId")
	detail, err := s.wsMgr.LoadLesson(phaseID, lessonID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	note, _ := s.store.GetNote(lessonID)
	writeJSON(w, http.StatusOK, map[string]any{
		"lesson": detail,
		"note":   note,
	})
}

func (s *Server) handleGetProgress(w http.ResponseWriter, r *http.Request) {
	items, latest, err := s.store.ListProgress()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	runs, _ := s.store.ListTestRuns("", 25)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":          items,
		"lastVisited":    latest,
		"recentTestRuns": runs,
	})
}

func (s *Server) handlePostProgress(w http.ResponseWriter, r *http.Request) {
	var in db.LessonProgress
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.LessonID == "" || in.PhaseID == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("lessonId and phaseId are required"))
		return
	}
	saved, err := s.store.UpsertProgress(in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	lessonID := r.PathValue("lessonId")
	note, err := s.store.GetNote(lessonID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, note)
}

func (s *Server) handleSaveNote(w http.ResponseWriter, r *http.Request) {
	lessonID := r.PathValue("lessonId")
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.store.SaveNote(lessonID, body.Content)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	ws, err := s.wsMgr.EnsureWorkspace(labID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	snaps, _ := s.store.ListSnapshots(labID)
	runs, _ := s.store.ListTestRuns(labID, 10)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace": ws,
		"snapshots": snaps,
		"testRuns":  runs,
	})
}

func (s *Server) handleSaveWorkspace(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	var body struct {
		Files map[string]string `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ws, err := s.wsMgr.SaveFiles(labID, body.Files)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

func (s *Server) handleResetWorkspace(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	ws, err := s.wsMgr.ResetWorkspace(labID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

func (s *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	var body struct {
		Label string            `json:"label"`
		Files map[string]string `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Files) > 0 {
		if _, err := s.wsMgr.SaveFiles(labID, body.Files); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	ws, err := s.wsMgr.EnsureWorkspace(labID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	snap, err := s.store.CreateSnapshot(labID, body.Label, ws.Files)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleGetSolution(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	files, err := s.wsMgr.GetSolutionFiles(labID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"labId": labID,
		"files": files,
	})
}

type wsRunRequest struct {
	Files        map[string]string `json:"files,omitempty"`
	Race         bool              `json:"race"`
	TestFilter   string            `json:"testFilter,omitempty"`
	TimeoutSec   int               `json:"timeoutSec,omitempty"`
	SimDropRate  float64           `json:"simDropRate,omitempty"`
	SimDelayMs   int               `json:"simDelayMs,omitempty"`
	SimPartition string            `json:"simPartition,omitempty"`
}

func (s *Server) handleWSRun(w http.ResponseWriter, r *http.Request) {
	labID := r.PathValue("labId")
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var writeMu sync.Mutex
	sendFrame := func(payload map[string]any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = conn.WriteJSON(payload)
	}

	// Parse defaults from query params, then allow an optional JSON start message within 300ms
	// (or wait for message if ?mode=msg is passed).
	req := wsRunRequest{
		Race:         r.URL.Query().Get("race") == "true" || r.URL.Query().Get("race") == "1",
		TestFilter:   r.URL.Query().Get("testFilter"),
		SimPartition: r.URL.Query().Get("simPartition"),
		TimeoutSec:   30,
	}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("simDropRate"), 64); err == nil {
		req.SimDropRate = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("simDelayMs")); err == nil {
		req.SimDelayMs = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("timeoutSec")); err == nil && v > 0 {
		req.TimeoutSec = v
	}

	if r.URL.Query().Get("mode") == "msg" {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			sendFrame(map[string]any{"type": "error", "message": "failed reading run configuration"})
			return
		}
		_ = json.Unmarshal(msgBytes, &req)
		_ = conn.SetReadDeadline(time.Time{})
	}

	if len(req.Files) > 0 {
		if _, err := s.wsMgr.SaveFiles(labID, req.Files); err != nil {
			sendFrame(map[string]any{"type": "error", "message": err.Error()})
			return
		}
	}

	ws, err := s.wsMgr.EnsureWorkspace(labID)
	if err != nil {
		sendFrame(map[string]any{"type": "error", "message": err.Error()})
		return
	}

	ctx := r.Context()

	s.runMu.Lock()
	defer s.runMu.Unlock()

	sendFrame(map[string]any{
		"type":         "start",
		"labId":        labID,
		"race":         req.Race,
		"simDropRate":  req.SimDropRate,
		"simDelayMs":   req.SimDelayMs,
		"simPartition": req.SimPartition,
	})

	timeout := time.Duration(req.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	res, runErr := runner.Execute(ctx, runner.RunOptions{
		WorkDir:      ws.WorkspacePath,
		Race:         req.Race,
		TestFilter:   req.TestFilter,
		Timeout:      timeout,
		SimDropRate:  req.SimDropRate,
		SimDelayMs:   req.SimDelayMs,
		SimPartition: req.SimPartition,
		OnLog: func(line string) {
			sendFrame(map[string]any{
				"type": "log",
				"line": line,
			})
		},
		OnTrace: func(ev tracer.TraceEvent) {
			sendFrame(map[string]any{
				"type":  "trace",
				"event": ev,
			})
		},
		OnTestStatus: func(st tracer.TestStatusEvent) {
			sendFrame(map[string]any{
				"type":   "test_status",
				"status": st,
			})
		},
	})
	if runErr != nil {
		sendFrame(map[string]any{"type": "error", "message": runErr.Error()})
		return
	}

	rec, _ := s.store.RecordTestRun(db.TestRunRecord{
		LabID:         labID,
		Passed:        res.Passed,
		RaceEnabled:   req.Race,
		DropRate:      req.SimDropRate,
		DelayMs:       req.SimDelayMs,
		PartitionSpec: req.SimPartition,
		DurationMs:    res.DurationMs,
		TraceCount:    res.TraceCount,
		Output:        res.RawOutput,
	})

	sendFrame(map[string]any{
		"type":         "complete",
		"passed":       res.Passed,
		"exitCode":     res.ExitCode,
		"timedOut":     res.TimedOut,
		"raceDetected": res.RaceDetected,
		"durationMs":   res.DurationMs,
		"traceCount":   res.TraceCount,
		"runRecord":    rec,
	})
}

func (s *Server) handleAgyStatus(w http.ResponseWriter, r *http.Request) {
	binPath, err := s.agyBridge.ResolveBinary()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"available": false,
			"error":     err.Error(),
			"models":    []agy.ModelOption{},
		})
		return
	}
	models, modelsErr := s.agyBridge.ListModels(r.Context())
	if models == nil {
		models = []agy.ModelOption{}
	}
	resp := map[string]any{
		"available":  true,
		"binaryPath": binPath,
		"models":     models,
	}
	if modelsErr != nil {
		resp["modelsError"] = modelsErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAgentsStatus(w http.ResponseWriter, r *http.Request) {
	codePath, codeErr := s.codexBridge.ResolveBinary()
	agyPath, agyErr := s.agyBridge.ResolveBinary()
	agyStatus := map[string]any{"available": agyErr == nil, "models": []agy.ModelOption{}}
	if agyErr != nil {
		agyStatus["error"] = agyErr.Error()
	} else {
		agyStatus["binaryPath"] = agyPath
		if models, err := s.agyBridge.ListModels(r.Context()); err == nil && models != nil {
			agyStatus["models"] = models
		} else if err != nil {
			agyStatus["modelsError"] = err.Error()
		}
	}
	codeStatus := map[string]any{"available": codeErr == nil, "models": []agy.ModelOption{}}
	if codeErr != nil {
		codeStatus["error"] = codeErr.Error()
	} else {
		codeStatus["binaryPath"] = codePath
	}
	writeJSON(w, http.StatusOK, map[string]any{"agy": agyStatus, "codex": codeStatus})
}

func (s *Server) handleListAgySessions(w http.ResponseWriter, r *http.Request) {
	lessonID := r.URL.Query().Get("lessonId")
	sessions, err := s.store.ListAgySessions(lessonID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if sessions == nil {
		sessions = []db.AgySession{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) handleCreateAgySession(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Agent    string `json:"agent"`
		Title    string `json:"title"`
		LessonID string `json:"lessonId"`
		Model    string `json:"model"`
		Effort   string `json:"effort"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Agent == "" {
		body.Agent = "agy"
	}
	if body.Agent != "agy" && body.Agent != "codex" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported agent %q", body.Agent))
		return
	}
	id := "sess-" + uuid.NewString()[:8]
	sess, err := s.store.CreateAgentSession(id, body.Agent, body.Title, body.LessonID, body.Model, body.Effort)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": sess, "messages": []db.AgyMessage{}})
}

func (s *Server) handleGetAgySession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("sessionId")
	sess, msgs, err := s.store.GetAgySession(sessionID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if msgs == nil {
		msgs = []db.AgyMessage{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"session":  sess,
		"messages": msgs,
	})
}

func (s *Server) handleDeleteAgySession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("sessionId")
	if err := s.store.DeleteAgySession(sessionID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": sessionID})
}

type wsAgyChatRequest struct {
	Prompt      string `json:"prompt"`
	ContextNote string `json:"contextNote,omitempty"`
	Model       string `json:"model,omitempty"`
	Effort      string `json:"effort,omitempty"`
	LabID       string `json:"labId,omitempty"`
}

func (s *Server) handleWSAgyChat(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("sessionId")
	sess, _, err := s.store.GetAgySession(sessionID)
	if err != nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var writeMu sync.Mutex
	sendFrame := func(payload map[string]any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
		_ = conn.WriteJSON(payload)
	}

	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	_, rawMsg, err := conn.ReadMessage()
	if err != nil {
		sendFrame(map[string]any{"type": "error", "message": "failed to read prompt message"})
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	var req wsAgyChatRequest
	if err := json.Unmarshal(rawMsg, &req); err != nil || strings.TrimSpace(req.Prompt) == "" {
		sendFrame(map[string]any{"type": "error", "message": "prompt cannot be empty"})
		return
	}

	userMsg, _ := s.store.AppendAgyMessage(db.AgyMessage{
		SessionID: sessionID,
		Role:      "user",
		Content:   req.Prompt,
	})
	sendFrame(map[string]any{"type": "user_saved", "message": userMsg})

	composedPrompt := req.Prompt
	if strings.TrimSpace(req.ContextNote) != "" {
		composedPrompt = fmt.Sprintf("[DistSys Studio Context]\n%s\n\n[User Request]\n%s",
			strings.TrimSpace(req.ContextNote), req.Prompt)
	}

	workDir := s.wsMgr.CurriculumDir()
	if req.LabID != "" {
		if ws, err := s.wsMgr.EnsureWorkspace(req.LabID); err == nil {
			workDir = ws.WorkspacePath
		}
	}

	effModel := req.Model
	if effModel == "" {
		effModel = sess.Model
	}
	effEffort := req.Effort
	if effEffort == "" {
		effEffort = sess.Effort
	}

	var response, conversationID string
	var durationMs int64
	var totalTokens int
	var toolsUsed []agy.ToolEvent
	onInit := func(convID string) {
		_ = s.store.UpdateAgySessionMeta(sessionID, convID, effModel, effEffort)
		sendFrame(map[string]any{"type": "init", "agyConversationId": convID})
	}
	onDelta := func(delta string) { sendFrame(map[string]any{"type": "delta", "delta": delta}) }
	onTool := func(tev agy.ToolEvent) { sendFrame(map[string]any{"type": "tool", "tool": tev}) }
	if sess.Agent == "codex" {
		res, streamErr := s.codexBridge.StreamPrompt(r.Context(), codex.StreamOptions{
			Prompt: composedPrompt, ConversationID: sess.AgyConversationID,
			Model: effModel, Effort: effEffort, WorkDir: workDir,
			OnInit: onInit, OnDelta: onDelta,
			OnTool: func(t codex.ToolEvent) { onTool(agy.ToolEvent{ToolName: t.ToolName, State: t.State}) },
		})
		if streamErr != nil {
			sendFrame(map[string]any{"type": "error", "message": streamErr.Error()})
			return
		}
		response, conversationID, durationMs, totalTokens = res.Response, res.ConversationID, res.DurationMs, res.TotalTokens
		for _, t := range res.ToolsUsed {
			toolsUsed = append(toolsUsed, agy.ToolEvent{ToolName: t.ToolName, State: t.State})
		}
	} else {
		res, streamErr := s.agyBridge.StreamPrompt(r.Context(), agy.StreamOptions{
			Prompt:            composedPrompt,
			AgyConversationID: sess.AgyConversationID,
			Model:             effModel,
			Effort:            effEffort,
			WorkDir:           workDir,
			OnInit:            onInit,
			OnDelta:           onDelta,
			OnTool:            onTool,
		})
		if streamErr != nil {
			sendFrame(map[string]any{"type": "error", "message": streamErr.Error()})
			return
		}
		response, conversationID, durationMs, totalTokens, toolsUsed = res.Response, res.AgyConversationID, res.DurationMs, res.TotalTokens, res.ToolsUsed
	}

	_ = s.store.UpdateAgySessionMeta(sessionID, conversationID, effModel, effEffort)
	toolsRaw, _ := json.Marshal(toolsUsed)
	assistantMsg, _ := s.store.AppendAgyMessage(db.AgyMessage{
		SessionID:   sessionID,
		Role:        "assistant",
		Content:     response,
		ToolsJSON:   string(toolsRaw),
		DurationMs:  durationMs,
		TokensTotal: totalTokens,
	})

	sendFrame(map[string]any{
		"type":              "complete",
		"agyConversationId": conversationID,
		"message":           assistantMsg,
		"durationMs":        durationMs,
		"totalTokens":       totalTokens,
	})
}
