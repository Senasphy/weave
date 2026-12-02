package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"weave/internal/engine"
	"weave/internal/graph"
	"weave/internal/store"
)

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	wfID := chi.URLParam(r, "id")
	nStr := chi.URLParam(r, "n")
	n, err := strconv.Atoi(nStr)
	if err != nil {
		WriteProblem(w, http.StatusBadRequest, "bad_request", "Invalid version number", err.Error())
		return
	}

	// Verify workflow ownership before creating run (BOLA protection)
	if _, err := s.store.GetWorkflow(r.Context(), wsID, wfID); err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Workflow Not Found", err.Error())
		return
	}

	ver, err := s.store.GetWorkflowVersion(r.Context(), wfID, n)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Workflow Version Not Found", err.Error())
		return
	}

	var req struct {
		Input           any            `json:"input"`
		BudgetOverrides *graph.Budgets `json:"budget_overrides"`
		Mock            bool           `json:"mock"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		WriteProblem(w, http.StatusBadRequest, "invalid_json", "Invalid request body", err.Error())
		return
	}

	var g graph.WorkflowGraph
	if err := json.Unmarshal(ver.Graph, &g); err != nil {
		WriteProblem(w, http.StatusInternalServerError, "invalid_version_graph", "Corrupt version graph", err.Error())
		return
	}

	if req.BudgetOverrides != nil {
		g.Budgets = req.BudgetOverrides
	}

	runID := uuid.New().String()

	// Create database run record first to satisfy foreign key constraints
	_, err = s.store.CreateRunRecord(r.Context(), runID, wsID, ver.ID, req.Input, g.Budgets)
	if err != nil {
		WriteProblem(w, http.StatusInternalServerError, "db_error", "Failed to persist run", err.Error())
		return
	}

	// Create run through engine
	runState, err := s.engine.CreateRunWithID(r.Context(), runID, &g, ver.ID, req.Input)
	if err != nil {
		WriteProblem(w, http.StatusInternalServerError, "create_run_failed", "Failed to create run", err.Error())
		return
	}

	// Persist execution job to durable worker queue; only fall back to inline goroutine if no queue store is configured
	if s.store != nil {
		if err := s.store.EnqueueJob(r.Context(), runState.RunID, "", "run_start", nil); err != nil {
			WriteProblem(w, http.StatusInternalServerError, "enqueue_failed", "Failed to enqueue run job", err.Error())
			return
		}
		s.engine.RegisterGraph(runState.RunID, &g)
	} else {
		go func(runID string, graphCopy graph.WorkflowGraph) {
			s.engine.RegisterGraph(runID, &graphCopy)
			_ = s.engine.StartRun(context.Background(), runID)
		}(runState.RunID, g)
	}

	runRec, err := s.store.GetRunRecord(r.Context(), runState.RunID)
	if err != nil {
		WriteJSON(w, http.StatusCreated, runState)
		return
	}

	WriteJSON(w, http.StatusCreated, runRec)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	status := r.URL.Query().Get("status")
	runs, err := s.store.ListRuns(r.Context(), wsID, status)
	if err != nil {
		WriteProblem(w, http.StatusInternalServerError, "internal_error", "Failed to list runs", err.Error())
		return
	}
	if runs == nil {
		runs = []store.RunRecord{}
	}
	WriteJSON(w, http.StatusOK, runs)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")
	rec, err := s.store.GetRunRecord(r.Context(), id)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Run Not Found", err.Error())
		return
	}

	if rec.WorkspaceID != "" && rec.WorkspaceID != wsID {
		WriteProblem(w, http.StatusForbidden, "forbidden", "Access Denied", "Run belongs to another workspace")
		return
	}

	WriteJSON(w, http.StatusOK, rec)
}

func (s *Server) handleGetRunEvents(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")

	rec, err := s.store.GetRunRecord(r.Context(), id)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Run Not Found", err.Error())
		return
	}

	if rec.WorkspaceID != "" && rec.WorkspaceID != wsID {
		WriteProblem(w, http.StatusForbidden, "forbidden", "Access Denied", "Run belongs to another workspace")
		return
	}

	afterSeqStr := r.URL.Query().Get("after_seq")
	var afterSeq int64 = 0
	if afterSeqStr != "" {
		afterSeq, _ = strconv.ParseInt(afterSeqStr, 10, 64)
	}

	events, err := s.store.GetEvents(r.Context(), id, afterSeq)
	if err != nil {
		WriteProblem(w, http.StatusInternalServerError, "internal_error", "Failed to fetch events", err.Error())
		return
	}
	if events == nil {
		events = []engine.Event{}
	}
	WriteJSON(w, http.StatusOK, events)
}

func (s *Server) handleStreamRunEvents(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	flusher, okFlush := w.(http.Flusher)
	if !okFlush {
		WriteProblem(w, http.StatusInternalServerError, "sse_unsupported", "Streaming not supported", "")
		return
	}

	runID := chi.URLParam(r, "id")

	// Verify run exists and belongs to caller's workspace (BOLA protection)
	runRec, err := s.store.GetRunRecord(r.Context(), runID)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Run Not Found", err.Error())
		return
	}

	if runRec.WorkspaceID != "" && runRec.WorkspaceID != wsID {
		WriteProblem(w, http.StatusForbidden, "forbidden", "Access Denied", "Run belongs to another workspace")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Determine starting sequence number from Last-Event-ID or query parameter
	var lastSeq int64 = 0
	if lastHeader := r.Header.Get("Last-Event-ID"); lastHeader != "" {
		lastSeq, _ = strconv.ParseInt(lastHeader, 10, 64)
	} else if q := r.URL.Query().Get("after_seq"); q != "" {
		lastSeq, _ = strconv.ParseInt(q, 10, 64)
	}

	// SMELL-9 fix: Subscribe to real-time pub/sub broker before fetching backlog to avoid missing events
	eventCh, unsubscribe := s.engine.Subscribe(runID)
	defer unsubscribe()

	// Initial catch-up from persistent store (single database read)
	events, err := s.store.GetEvents(r.Context(), runID, lastSeq)
	if err == nil && len(events) > 0 {
		for _, ev := range events {
			evJSON, _ := json.Marshal(ev)
			fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, evJSON)
			if ev.Seq > lastSeq {
				lastSeq = ev.Seq
			}
		}
		flusher.Flush()
	}

	// Check if run already concluded
	currentRun, err := s.store.GetRunRecord(r.Context(), runID)
	if err == nil {
		st := engine.RunStatus(currentRun.Status)
		if st.IsTerminal() {
			return
		}
	}

	// Stream live events directly from in-memory pub-sub broker (0 DB polling)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return

		case ev, ok := <-eventCh:
			if !ok {
				return
			}
			if ev.Seq <= lastSeq {
				continue
			}
			evJSON, _ := json.Marshal(ev)
			fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, evJSON)
			flusher.Flush()
			lastSeq = ev.Seq

			if ev.Type == engine.EventRunSucceeded || ev.Type == engine.EventRunFailed ||
				ev.Type == engine.EventRunCancelled || ev.Type == engine.EventRunBudgetExceeded {
				return
			}

		case <-heartbeat.C:
			// Periodic keepalive comment to prevent reverse proxies and cloud gateways from closing idle SSE
			fmt.Fprintf(w, ":ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")

	runRec, err := s.store.GetRunRecord(r.Context(), id)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Run Not Found", err.Error())
		return
	}

	if runRec.WorkspaceID != "" && runRec.WorkspaceID != wsID {
		WriteProblem(w, http.StatusForbidden, "forbidden", "Access Denied", "Run belongs to another workspace")
		return
	}

	if err := s.engine.CancelRun(r.Context(), id); err != nil {
		WriteProblem(w, http.StatusInternalServerError, "cancel_failed", "Failed to cancel run", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "run_cancelled"})
}

func (s *Server) handleReplayRun(w http.ResponseWriter, r *http.Request) {
	wsID, ok := s.resolveWorkspace(w, r)
	if !ok {
		return
	}

	originalRunID := chi.URLParam(r, "id")

	runRec, err := s.store.GetRunRecord(r.Context(), originalRunID)
	if err != nil {
		WriteProblem(w, http.StatusNotFound, "not_found", "Original run not found", err.Error())
		return
	}

	if runRec.WorkspaceID != "" && runRec.WorkspaceID != wsID {
		WriteProblem(w, http.StatusForbidden, "forbidden", "Access Denied", "Run belongs to another workspace")
		return
	}

	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		WriteProblem(w, http.StatusBadRequest, "invalid_json", "Invalid request body", err.Error())
		return
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "recorded"
	}
	if mode != "recorded" && mode != "live_from_step" {
		WriteProblem(w, http.StatusBadRequest, "invalid_mode", "Invalid replay mode", "mode must be 'recorded' or 'live_from_step'")
		return
	}

	events, err := s.store.GetEvents(r.Context(), originalRunID, 0)
	if err != nil || len(events) == 0 {
		WriteProblem(w, http.StatusNotFound, "not_found", "Original run has no events", "")
		return
	}

	replayedState := engine.FoldEvents(originalRunID, events)
	WriteJSON(w, http.StatusOK, map[string]any{
		"replay_mode": mode,
		"state":       replayedState,
	})
}
