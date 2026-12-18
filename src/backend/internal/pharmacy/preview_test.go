package pharmacy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/pharmacy"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

func TestPharmacistQRPreviewDataMinimizationAndStatuses(t *testing.T) {
	pool := testutil.SetupSeededDB(t)
	ctx := context.Background()

	// Insert prescription with J18.9 diagnosis and sensitive notes; PatientUserID also has a seeded allergy.
	var diagID int
	if err := pool.QueryRow(ctx, `SELECT id FROM icd10_codes WHERE code = 'J18.9'`).Scan(&diagID); err != nil {
		t.Fatalf("lookup J18.9: %v", err)
	}
	formID := uuid.MustParse("20000000-0000-0000-0000-000000000015")
	brandID := uuid.MustParse("30000000-0000-0000-0000-000000000015")
	rxID := uuid.New()
	itemID := uuid.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO prescriptions (id, prescription_number, doctor_id, clinic_id, patient_id, diagnosis_id, status, valid_until, notes)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', $7, 'CONFIDENTIAL_CLINICAL_NOTE_DO_NOT_LEAK')
	`, rxID, "RX-PRIV-"+rxID.String()[:8], seed.DoctorUserID, seed.ClinicOrgID, seed.PatientUserID, diagID, time.Now().UTC().Add(30*24*time.Hour)); err != nil {
		t.Fatalf("insert rx: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO prescription_items (id, prescription_id, medicine_form_id, dosage_value, dosage_unit, frequency, duration_days, quantity_prescribed)
		VALUES ($1, $2, $3, 500, 'mg', '2x/day', 5, 5)
	`, itemID, rxID, formID); err != nil {
		t.Fatalf("insert item: %v", err)
	}

	auditLogger := audit.NewPGLoggerWithPool(pool)
	qrRepo := qr.NewPGRepository(pool)
	qrSvc := qr.NewService(qrRepo, 60*time.Second, 90*time.Second)
	verifier, err := pki.NewMockVerifier("test", true, "preview-test-secret")
	if err != nil {
		t.Fatalf("NewMockVerifier: %v", err)
	}
	pharmSvc := pharmacy.NewService(pool, qrRepo, pki.NewPGRepository(), verifier, auditLogger, nil)
	h := pharmacy.NewHandler(pharmSvc, nil)
	h.SetAuditLogger(auditLogger)

	const jwtSecret = "preview-test-jwt-secret-32-chars"
	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware: auth.RequireAuth(jwtSecret),
		RegisterRoutes: h.RegisterRoutes,
	})
	srv := httptest.NewServer(router)
	defer srv.Close()

	pharmTok, _ := auth.SignAccessToken(jwtSecret, auth.ActorContext{
		UserID: seed.PharmacistUserID,
		IIN:    "920721402851",
		Role:   auth.RolePharmacist,
	}, 15*time.Minute)
	docTok, _ := auth.SignAccessToken(jwtSecret, auth.ActorContext{
		UserID: seed.DoctorUserID,
		IIN:    "840315301294",
		Role:   auth.RoleDoctor,
	}, 15*time.Minute)

	doReq := func(method, path, tok string, body any) (int, []byte) {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, _ := http.NewRequest(method, srv.URL+path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	issued, err := qrSvc.IssueToken(ctx, itemID, seed.PatientUserID)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}

	// 1. Non-pharmacist (doctor) rejected with 403.
	codeDoc, _ := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", docTok, pharmacy.PreviewRequest{Token: issued.Token})
	if codeDoc != http.StatusForbidden {
		t.Fatalf("expected 403 for doctor preview, got %d", codeDoc)
	}

	// 2. Empty token -> 400.
	codeEmpty, _ := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", pharmTok, pharmacy.PreviewRequest{Token: "   "})
	if codeEmpty != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty token, got %d", codeEmpty)
	}

	// 3. Unknown token -> 404.
	code404, _ := doReq(http.MethodGet, "/api/v1/prescriptions/verify/unknown-token-xyz", pharmTok, nil)
	if code404 != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown token, got %d", code404)
	}

	// 4. Valid POST preview AND GET verify -> 200 with zero diagnosis/notes/allergies keys or values.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/pharmacy/qr/preview", pharmacy.PreviewRequest{Token: issued.Token}},
		{http.MethodGet, "/api/v1/prescriptions/verify/" + issued.Token, nil},
	} {
		code, raw := doReq(tc.method, tc.path, pharmTok, tc.body)
		if code != http.StatusOK {
			t.Fatalf("%s %s: expected 200, got %d: %s", tc.method, tc.path, code, string(raw))
		}
		bodyText := string(raw)
		for _, forbidden := range []string{
			"icd10", "diagnosis", "allergies", "allergy",
			"J18.9", "Пневмония", "CONFIDENTIAL_CLINICAL_NOTE_DO_NOT_LEAK",
		} {
			if strings.Contains(strings.ToLower(bodyText), strings.ToLower(forbidden)) {
				t.Fatalf("%s %s leaked restricted clinical field/value %q in payload: %s", tc.method, tc.path, forbidden, bodyText)
			}
		}

		var parsed pharmacy.QRPreviewResponse
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("unmarshal preview: %v", err)
		}
		if parsed.PrescriptionItemID != itemID || parsed.QuantityRemaining != 5 || len(parsed.AllowedBrands) == 0 {
			t.Fatalf("unexpected preview response: %+v", parsed)
		}
	}

	// 4a. Multi-role actor with pharmacist role is allowed to preview.
	multiTok, _ := auth.SignAccessToken(jwtSecret, auth.ActorContext{
		UserID: seed.PharmacistUserID,
		IIN:    "920721402851",
		Role:   auth.RoleAdmin,
		Roles:  []string{auth.RoleAdmin, auth.RolePharmacist},
	}, 15*time.Minute)
	if code, raw := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", multiTok, pharmacy.PreviewRequest{Token: issued.Token}); code != http.StatusOK {
		t.Fatalf("expected 200 for multi-role pharmacist preview, got %d: %s", code, string(raw))
	}

	// 4b. Unverified pharmacist profile -> 403 on preview and verify.
	if _, err := pool.Exec(ctx, `UPDATE pharmacist_profiles SET is_verified = false WHERE user_id = $1`, seed.PharmacistUserID); err != nil {
		t.Fatalf("unverify pharmacist: %v", err)
	}
	if code, _ := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", pharmTok, pharmacy.PreviewRequest{Token: issued.Token}); code != http.StatusForbidden {
		t.Fatalf("expected 403 for unverified pharmacist preview, got %d", code)
	}
	if code, _ := doReq(http.MethodGet, "/api/v1/prescriptions/verify/"+issued.Token, pharmTok, nil); code != http.StatusForbidden {
		t.Fatalf("expected 403 for unverified pharmacist verify, got %d", code)
	}
	if _, err := pool.Exec(ctx, `UPDATE pharmacist_profiles SET is_verified = true WHERE user_id = $1`, seed.PharmacistUserID); err != nil {
		t.Fatalf("re-verify pharmacist: %v", err)
	}

	// 5. Expired token -> 410 Gone.
	expiredRaw := "erx_expired_preview_token"
	if _, err := qrRepo.InsertToken(ctx, itemID, qr.HashToken(expiredRaw), "nonce-exp", time.Now().UTC().Add(-2*time.Minute)); err != nil {
		t.Fatalf("insert expired token: %v", err)
	}
	code410, _ := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", pharmTok, pharmacy.PreviewRequest{Token: expiredRaw})
	if code410 != http.StatusGone {
		t.Fatalf("expected 410 for expired token, got %d", code410)
	}

	// 6. Dispense partially, then previewing that consumed token returns 409 WITH prior_dispense metadata.
	issued2, err := qrSvc.IssueToken(ctx, itemID, seed.PatientUserID)
	if err != nil {
		t.Fatalf("IssueToken #2: %v", err)
	}
	canonical, _ := pharmacy.BuildDispensingCanonical(issued2.Token, "920721402851", brandID, 2)
	cms, _ := pki.CreateTestEnvelope("preview-test-secret", "920721402851", "PHARM-CERT", canonical)
	codeDisp, rawDisp := doReq(http.MethodPost, "/api/v1/pharmacy/dispense", pharmTok, pharmacy.DispenseRequest{
		QRToken:         issued2.Token,
		MedicineBrandID: brandID,
		Quantity:        2,
		CMSSignature:    cms,
	})
	if codeDisp != http.StatusOK {
		t.Fatalf("expected 200 on partial dispense, got %d: %s", codeDisp, string(rawDisp))
	}

	code409, raw409 := doReq(http.MethodPost, "/api/v1/pharmacy/qr/preview", pharmTok, pharmacy.PreviewRequest{Token: issued2.Token})
	if code409 != http.StatusConflict {
		t.Fatalf("expected 409 on already-consumed preview, got %d: %s", code409, string(raw409))
	}
	if !strings.Contains(string(raw409), "prior_dispense") || !strings.Contains(string(raw409), "Europharma") {
		t.Fatalf("expected prior_dispense metadata in 409 body, got: %s", string(raw409))
	}
}
