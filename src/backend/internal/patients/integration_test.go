package patients_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/patients"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

const testJWTKey = "patients-test-jwt-signing-key-32-chars"

func newPatientsTestServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.SetupSeededDB(t)
	auditLogger := audit.NewPGLoggerWithPool(pool)
	repo := patients.NewPGRepository(pool)
	h := patients.NewHandler(repo, auditLogger, nil)

	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware: auth.RequireAuth(testJWTKey),
		RegisterRoutes: func(r chi.Router) {
			h.RegisterRoutes(r)
		},
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, pool
}

func issueToken(t *testing.T, actor auth.ActorContext) string {
	t.Helper()
	tok, err := auth.SignAccessToken(testJWTKey, actor, 15*time.Minute)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	return tok
}

func TestPatientLookupAllergiesAndHistory(t *testing.T) {
	srv, pool := newPatientsTestServer(t)
	ctx := context.Background()

	// Insert one active prescription for PatientUserID so history endpoint returns real items.
	var diagID int
	if err := pool.QueryRow(ctx, `SELECT id FROM icd10_codes WHERE code = 'J18.9'`).Scan(&diagID); err != nil {
		t.Fatalf("lookup J18.9: %v", err)
	}
	rxID := uuid.New()
	formID := uuid.MustParse("20000000-0000-0000-0000-000000000015")
	if _, err := pool.Exec(ctx, `
		INSERT INTO prescriptions (id, prescription_number, doctor_id, clinic_id, patient_id, diagnosis_id, status, valid_until)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7)
	`, rxID, "RX-PAT-"+rxID.String()[:8], seed.DoctorUserID, seed.ClinicOrgID, seed.PatientUserID, diagID, time.Now().UTC().Add(30*24*time.Hour)); err != nil {
		t.Fatalf("insert rx: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO prescription_items (prescription_id, medicine_form_id, dosage_value, dosage_unit, frequency, duration_days, quantity_prescribed)
		VALUES ($1, $2, 500, 'mg', '2x/day', 5, 10)
	`, rxID, formID); err != nil {
		t.Fatalf("insert rx item: %v", err)
	}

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

	// 1. Patient calling /patients/{iin} -> 403.
	resp403 := doGet("/api/v1/patients/981105303419", patientTok)
	resp403.Body.Close()
	if resp403.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for patient role, got %d", resp403.StatusCode)
	}

	// 2. Bad IIN -> 400; non-existent patient IIN -> 404.
	resp400 := doGet("/api/v1/patients/bad-iin", doctorTok)
	resp400.Body.Close()
	if resp400.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid IIN, got %d", resp400.StatusCode)
	}
	resp404 := doGet("/api/v1/patients/999999999999", doctorTok)
	resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown patient IIN, got %d", resp404.StatusCode)
	}

	// 3. Doctor lookup of adult patient returns profile + seeded allergy.
	respProfile := doGet("/api/v1/patients/981105303419", doctorTok)
	defer respProfile.Body.Close()
	if respProfile.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on patient lookup, got %d", respProfile.StatusCode)
	}
	var profile patients.PatientProfileResponse
	if err := json.NewDecoder(respProfile.Body).Decode(&profile); err != nil {
		t.Fatalf("decode patient profile: %v", err)
	}
	if profile.ID != seed.PatientUserID || profile.DateOfBirth != "1998-11-05" || len(profile.Allergies) == 0 {
		t.Fatalf("unexpected patient profile: %+v", profile)
	}

	// 4. Prescription history returns paginated active prescription + items, and invalid status -> 400.
	respBadStatus := doGet("/api/v1/patients/981105303419/prescriptions?status=bogus", doctorTok)
	respBadStatus.Body.Close()
	if respBadStatus.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status filter, got %d", respBadStatus.StatusCode)
	}

	respHist := doGet("/api/v1/patients/981105303419/prescriptions?status=active&limit=10&offset=0", doctorTok)
	defer respHist.Body.Close()
	if respHist.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on patient prescriptions, got %d", respHist.StatusCode)
	}
	var hist patients.PrescriptionHistoryResponse
	if err := json.NewDecoder(respHist.Body).Decode(&hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if hist.Total != 1 || len(hist.Prescriptions) != 1 || len(hist.Prescriptions[0].Items) != 1 {
		t.Fatalf("unexpected prescription history: %+v", hist)
	}

	// 5. Verify patient:viewed audit entry was recorded on chart lookup (B-12).
	var viewCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE actor_id = $1 AND action = 'patient:viewed' AND entity_type = 'patient' AND entity_id = $2
	`, seed.DoctorUserID, seed.PatientUserID).Scan(&viewCount); err != nil {
		t.Fatalf("count patient:viewed audits: %v", err)
	}
	if viewCount != 1 {
		t.Fatalf("expected 1 patient:viewed audit record, got %d", viewCount)
	}
}
