package catalogs_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/catalogs"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

const testJWTKey = "catalogs-test-jwt-signing-key-32-chars"

func newCatalogsTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	pool := testutil.SetupSeededDB(t)
	auditLogger := audit.NewPGLoggerWithPool(pool)
	repo := catalogs.NewPGRepository(pool)
	h := catalogs.NewHandler(repo, auditLogger, nil)

	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware: auth.RequireAuth(testJWTKey),
		RegisterRoutes: func(r chi.Router) {
			h.RegisterRoutes(r)
		},
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func issueToken(t *testing.T, actor auth.ActorContext) string {
	t.Helper()
	tok, err := auth.SignAccessToken(testJWTKey, actor, 15*time.Minute)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	return tok
}

func TestCatalogSearchAndLatency(t *testing.T) {
	srv := newCatalogsTestServer(t)

	doctorTok := issueToken(t, auth.ActorContext{
		UserID: seed.DoctorUserID,
		IIN:    "840315301294",
		Role:   auth.RoleDoctor,
	})
	patientTok := issueToken(t, auth.ActorContext{
		UserID: seed.PatientUserID,
		IIN:    "981105303419",
		Role:   auth.RolePatient,
	})

	doGet := func(path, tok string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return resp
	}

	// 1. Patient must receive 403 on catalog endpoints.
	resp403 := doGet("/api/v1/catalogs/icd10?q=J18", patientTok)
	resp403.Body.Close()
	if resp403.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for patient on /catalogs/icd10, got %d", resp403.StatusCode)
	}

	// 2. Bad limit parameter returns 400.
	resp400 := doGet("/api/v1/catalogs/medications?limit=-5", doctorTok)
	resp400.Body.Close()
	if resp400.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative limit, got %d", resp400.StatusCode)
	}

	// 3. ICD-10 prefix search (`J18`) and Cyrillic trigram search (`пневм`), with warm latency < 100ms.
	warmResp := doGet("/api/v1/catalogs/icd10?q=J18", doctorTok)
	warmResp.Body.Close()
	if warmResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on ICD-10 search, got %d", warmResp.StatusCode)
	}

	start := time.Now()
	respICD := doGet("/api/v1/catalogs/icd10?q=J18", doctorTok)
	elapsedICD := time.Since(start)
	defer respICD.Body.Close()
	if respICD.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on warm ICD-10 search, got %d", respICD.StatusCode)
	}
	var icdOut struct {
		Items []catalogs.ICD10Code `json:"items"`
		Count int                  `json:"count"`
	}
	if err := json.NewDecoder(respICD.Body).Decode(&icdOut); err != nil {
		t.Fatalf("decode icd10: %v", err)
	}
	if icdOut.Count == 0 || icdOut.Items[0].Code != "J18.9" {
		t.Fatalf("expected J18.9 in ICD-10 results, got %+v", icdOut)
	}
	if elapsedICD >= 100*time.Millisecond {
		t.Fatalf("ICD-10 search exceeded 100ms SLA: %v", elapsedICD)
	}

	respCyr := doGet("/api/v1/catalogs/icd10?q=пневм", doctorTok)
	defer respCyr.Body.Close()
	var cyrOut struct {
		Items []catalogs.ICD10Code `json:"items"`
		Count int                  `json:"count"`
	}
	if err := json.NewDecoder(respCyr.Body).Decode(&cyrOut); err != nil {
		t.Fatalf("decode cyrillic icd10: %v", err)
	}
	if cyrOut.Count == 0 {
		t.Fatal("expected Cyrillic pneumonia match in icd10 catalog")
	}

	// 4. Medication INN + batch-loaded forms & brands search with warm latency < 100ms.
	warmMed := doGet("/api/v1/catalogs/medications?q=Amox", doctorTok)
	warmMed.Body.Close()

	startMed := time.Now()
	respMed := doGet("/api/v1/catalogs/medications?q=Amox", doctorTok)
	elapsedMed := time.Since(startMed)
	defer respMed.Body.Close()
	if respMed.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on medication search, got %d", respMed.StatusCode)
	}
	var medOut struct {
		Items []catalogs.Medication `json:"items"`
		Count int                   `json:"count"`
	}
	if err := json.NewDecoder(respMed.Body).Decode(&medOut); err != nil {
		t.Fatalf("decode medications: %v", err)
	}
	if medOut.Count == 0 || len(medOut.Items[0].Forms) == 0 || len(medOut.Items[0].Forms[0].Brands) == 0 {
		t.Fatalf("expected Amoxicillin with batch-loaded forms and brands, got %+v", medOut)
	}
	if elapsedMed >= 100*time.Millisecond {
		t.Fatalf("medication search exceeded 100ms SLA: %v", elapsedMed)
	}

	// 5. Empty query returns full catalog capped by limit.
	respAll := doGet("/api/v1/catalogs/medications?limit=5", doctorTok)
	defer respAll.Body.Close()
	var allOut struct {
		Items []catalogs.Medication `json:"items"`
		Count int                   `json:"count"`
	}
	if err := json.NewDecoder(respAll.Body).Decode(&allOut); err != nil {
		t.Fatalf("decode all medications: %v", err)
	}
	if allOut.Count != 5 {
		t.Fatalf("expected 5 capped items, got %d", allOut.Count)
	}
}
