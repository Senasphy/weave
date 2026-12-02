package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"weave/internal/engine"
	"weave/internal/graph"
	"weave/internal/llm"
	"weave/internal/store"
	"weave/internal/tools"
)

func getTestDatabaseURL() string {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://postgres@localhost:5432/weave?sslmode=disable"
	}
	return url
}

func setupTestServer(t *testing.T) (*Server, *store.PostgresStore) {
	t.Helper()
	ctx := context.Background()
	dbURL := getTestDatabaseURL()
	st, err := store.NewPostgresStore(ctx, dbURL)
	if err != nil {
		t.Skipf("Skipping API integration test (no local database): %v", err)
		return nil, nil
	}

	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	clock := engine.RealClock{}
	idGen := engine.DefaultIDGen{}

	eng, err := engine.NewEngine(st, fakeLLM, fakeTools, clock, idGen)
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	srv := NewServer(eng, st)
	return srv, st
}

func TestAPI_Healthz(t *testing.T) {
	srv, st := setupTestServer(t)
	if srv == nil {
		return
	}
	defer st.Close()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestAPI_WorkflowLifecycle(t *testing.T) {
	srv, st := setupTestServer(t)
	if srv == nil {
		return
	}
	defer st.Close()

	// 1. Create Workflow
	createBody, _ := json.Marshal(map[string]any{
		"name":        "api-test-workflow",
		"description": "Integration test workflow",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/workflows", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var wf store.WorkflowRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &wf)
	if wf.ID == "" {
		t.Fatalf("expected workflow ID, got empty")
	}

	// 2. Put Invalid Draft & Validate -> should report errors
	invalidDraft := map[string]any{
		"schema_version": "1",
		"name":           "api-test-workflow",
		"nodes":          []any{},
		"edges":          []any{},
	}
	draftBody, _ := json.Marshal(invalidDraft)
	req = httptest.NewRequest(http.MethodPut, "/v1/workflows/"+wf.ID+"/draft", bytes.NewReader(draftBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Validate invalid draft
	req = httptest.NewRequest(http.MethodPost, "/v1/workflows/"+wf.ID+"/validate", nil)
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	var valRes struct {
		Valid       bool               `json:"valid"`
		Diagnostics []graph.Diagnostic `json:"diagnostics"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &valRes)
	if valRes.Valid {
		t.Fatalf("expected invalid draft to fail validation")
	}

	// Attempt publish -> should return 422
	req = httptest.NewRequest(http.MethodPost, "/v1/workflows/"+wf.ID+"/publish", nil)
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity, got %d", rec.Code)
	}

	// 3. Put Valid Draft & Publish
	validDraft := map[string]any{
		"schema_version": "1",
		"name":           "api-test-workflow",
		"budgets": map[string]any{
			"max_wall_seconds": 300,
			"max_tokens":       50000,
		},
		"nodes": []map[string]any{
			{
				"id":            "agent_1",
				"type":          "agent",
				"is_entry":      true,
				"model":         map[string]any{"provider": "mock", "name": "mock-llm"},
				"system_prompt": "You are a test agent.",
				"output_schema": map[string]any{"type": "object"},
			},
		},
		"edges": []any{},
	}
	validDraftBytes, _ := json.Marshal(validDraft)
	req = httptest.NewRequest(http.MethodPut, "/v1/workflows/"+wf.ID+"/draft", bytes.NewReader(validDraftBytes))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid draft save, got %d", rec.Code)
	}

	// Publish
	req = httptest.NewRequest(http.MethodPost, "/v1/workflows/"+wf.ID+"/publish", nil)
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on publish, got %d: %s", rec.Code, rec.Body.String())
	}

	var ver store.VersionRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &ver)
	if ver.VersionNumber != 1 {
		t.Fatalf("expected version 1, got %d", ver.VersionNumber)
	}

	// 4. Trigger Run
	runReqBody, _ := json.Marshal(map[string]any{
		"input": map[string]any{"hello": "world"},
	})
	req = httptest.NewRequest(http.MethodPost, "/v1/workflows/"+wf.ID+"/versions/1/runs", bytes.NewReader(runReqBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on run trigger, got %d: %s", rec.Code, rec.Body.String())
	}

	var runRec store.RunRecord
	_ = json.Unmarshal(rec.Body.Bytes(), &runRec)
	if runRec.ID == "" {
		t.Fatalf("expected run ID, got empty")
	}

	// Allow background goroutine to execute
	time.Sleep(100 * time.Millisecond)

	// Fetch Run Events
	req = httptest.NewRequest(http.MethodGet, "/v1/runs/"+runRec.ID+"/events", nil)
	rec = httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on get events, got %d", rec.Code)
	}

	var events []engine.Event
	_ = json.Unmarshal(rec.Body.Bytes(), &events)
	if len(events) == 0 {
		t.Fatalf("expected run events to be logged, got 0")
	}
}

func TestAPI_AuthMe(t *testing.T) {
	srv, _ := setupTestServer(t)
	if srv == nil {
		return
	}

	// 1. Unauthenticated request to /v1/me
	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if res["authenticated"] != false {
		t.Fatalf("expected unauthenticated, got %v", res["authenticated"])
	}
	if res["workspace_id"] != defaultWorkspaceID {
		t.Fatalf("expected default workspace id, got %v", res["workspace_id"])
	}
}

func TestAPI_CORS_Rejection(t *testing.T) {
	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	memStore := engine.NewMemStore()
	eng, _ := engine.NewEngine(memStore, fakeLLM, fakeTools, engine.RealClock{}, engine.DefaultIDGen{})
	srv := NewServer(eng, nil)

	// Disallowed evil origin
	req := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req.Header.Set("Origin", "https://evil-attacker.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	allowOrigin := rec.Header().Get("Access-Control-Allow-Origin")
	if allowOrigin == "https://evil-attacker.com" || allowOrigin == "*" {
		t.Fatalf("CORS vulnerability: evil origin was allowed: %s", allowOrigin)
	}

	// Allowed localhost origin
	req2 := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req2.Header.Set("Origin", "http://localhost:3000")
	req2.Header.Set("Access-Control-Request-Method", "GET")
	rec2 := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec2, req2)

	if rec2.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("expected http://localhost:3000 to be allowed by CORS, got %s", rec2.Header().Get("Access-Control-Allow-Origin"))
	}

	// Allowed explicit Vercel deployment domain
	req3 := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req3.Header.Set("Origin", "https://weave-jet-three.vercel.app")
	req3.Header.Set("Access-Control-Request-Method", "GET")
	rec3 := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec3, req3)
	if rec3.Header().Get("Access-Control-Allow-Origin") != "https://weave-jet-three.vercel.app" {
		t.Fatalf("expected https://weave-jet-three.vercel.app to be allowed by CORS, got %s", rec3.Header().Get("Access-Control-Allow-Origin"))
	}
	if rec3.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("expected Access-Control-Allow-Credentials: true, got %s", rec3.Header().Get("Access-Control-Allow-Credentials"))
	}

	// Arbitrary *.vercel.app subdomain must NOT be allowed by default
	req4 := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req4.Header.Set("Origin", "https://evil-attacker.vercel.app")
	req4.Header.Set("Access-Control-Request-Method", "GET")
	rec4 := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec4, req4)
	if rec4.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("CORS vulnerability: arbitrary vercel.app subdomain was allowed: %s", rec4.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestAPI_CORS_TrailingSlash_And_Wildcard(t *testing.T) {
	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	memStore := engine.NewMemStore()
	eng, _ := engine.NewEngine(memStore, fakeLLM, fakeTools, engine.RealClock{}, engine.DefaultIDGen{})

	// Test with trailing slash in ALLOWED_ORIGINS (as provided by user)
	t.Setenv("ALLOWED_ORIGINS", "https://weave-orchestrator-main.vercel.app, https://weave-jet-three.vercel.app/")
	srv := NewServer(eng, nil)

	req := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req.Header.Set("Origin", "https://weave-jet-three.vercel.app")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Header().Get("Access-Control-Allow-Origin") != "https://weave-jet-three.vercel.app" {
		t.Fatalf("expected origin with trailing slash configured in ALLOWED_ORIGINS to match, got %s", rec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Test with ALLOWED_ORIGINS="*"
	t.Setenv("ALLOWED_ORIGINS", "*")
	srvWildcard := NewServer(eng, nil)

	req2 := httptest.NewRequest(http.MethodOptions, "/v1/workflows", nil)
	req2.Header.Set("Origin", "https://custom-preview.example.com")
	req2.Header.Set("Access-Control-Request-Method", "POST")
	rec2 := httptest.NewRecorder()
	srvWildcard.Router().ServeHTTP(rec2, req2)

	// Must reflect incoming origin rather than sending literal "*" (which breaks credentials mode in browsers)
	if rec2.Header().Get("Access-Control-Allow-Origin") != "https://custom-preview.example.com" {
		t.Fatalf("expected origin to be reflected dynamically for wildcard, got %s", rec2.Header().Get("Access-Control-Allow-Origin"))
	}
	if rec2.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("expected credentials to be allowed with reflected origin")
	}
}

func TestAPI_Auth_Enforcement(t *testing.T) {
	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	memStore := engine.NewMemStore()
	eng, _ := engine.NewEngine(memStore, fakeLLM, fakeTools, engine.RealClock{}, engine.DefaultIDGen{})
	srv := NewServer(eng, nil)
	srv.SetAuthRequired(true)

	// Unauthenticated request to /v1/workflows -> must return 401 Unauthorized
	req := httptest.NewRequest(http.MethodGet, "/v1/workflows", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for unauthenticated request, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAPI_Workspace_Tampering_Forbidden(t *testing.T) {
	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	memStore := engine.NewMemStore()
	eng, _ := engine.NewEngine(memStore, fakeLLM, fakeTools, engine.RealClock{}, engine.DefaultIDGen{})
	srv := NewServer(eng, nil)
	srv.SetAuthRequired(true)

	// Authenticated session for Workspace A
	userSess := &store.AuthSession{
		UserID:      "usr_123",
		WorkspaceID: "ws_alpha_1111",
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/workflows", nil)
	// Inject session into request context
	ctx := context.WithValue(req.Context(), authSessionContextKey, userSess)
	// Tampering attempt: caller tries to specify Workspace B in header
	req = req.WithContext(ctx)
	req.Header.Set("X-Workspace-ID", "ws_beta_2222")

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden when tampering with X-Workspace-ID, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAPI_Metrics_PrometheusFormat(t *testing.T) {
	fakeLLM := llm.NewMockProvider()
	fakeTools := tools.NewMockToolRunner()
	memStore := engine.NewMemStore()
	eng, _ := engine.NewEngine(memStore, fakeLLM, fakeTools, engine.RealClock{}, engine.DefaultIDGen{})
	srv := NewServer(eng, nil)

	// Unauthenticated request to /metrics must be rejected when auth is required
	unauthReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	unauthRec := httptest.NewRecorder()
	srv.Router().ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for unauthenticated /metrics, got %d", unauthRec.Code)
	}

	// Authenticated or auth-disabled request returns Prometheus metrics
	srv.SetAuthRequired(false)
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /metrics, got %d", rec.Code)
	}

	body := rec.Body.String()
	for _, expectedMetric := range []string{
		"weave_runs_total",
		"weave_runs_active",
		"weave_goroutines",
		"weave_memory_alloc_bytes",
	} {
		if !strings.Contains(body, expectedMetric) {
			t.Fatalf("expected /metrics output to contain %q, got:\n%s", expectedMetric, body)
		}
	}
}

