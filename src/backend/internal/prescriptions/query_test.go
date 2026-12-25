package prescriptions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/cds"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/prescriptions"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

const queryTestJWTKey = "rx-query-test-jwt-signing-key-32-chars"

func TestPrescriptionLifecycleCreateListDetailCancel(t *testing.T) {
	pool := testutil.SetupSeededDB(t)
	ctx := context.Background()
	auditLogger := audit.NewPGLoggerWithPool(pool)

	cdsRepo := cds.NewPGRepository(pool)
	cdsSvc := cds.NewService(cdsRepo, nil)
	rxRepo := prescriptions.NewPGRepository(pool)
	sigRepo := pki.NewPGRepository()
	verifier, err := pki.NewMockVerifier("test", true, "query-test-secret")
	if err != nil {
		t.Fatalf("NewMockVerifier: %v", err)
	}
	rxSvc := prescriptions.NewService(rxRepo, rxRepo, sigRepo, verifier, auditLogger, nil)
	rxSvc.SetCDSEngine(cdsSvc)
	rxLifecycle := prescriptions.NewLifecycleService(rxRepo, auditLogger, nil)
	rxLifecycle.SetCDSEngine(cdsSvc)
	rxHandler := prescriptions.NewHandler(rxSvc, nil)
	rxHandler.SetAuditLogger(auditLogger)
	rxHandler.SetLifecycleService(rxLifecycle)

	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware: auth.RequireAuth(queryTestJWTKey),
		RegisterRoutes: func(r chi.Router) {
			rxHandler.RegisterRoutes(r)
		},
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	issueTok := func(id uuid.UUID, iin, role string) string {
		tok, err := auth.SignAccessToken(queryTestJWTKey, auth.ActorContext{
			UserID: id,
			IIN:    iin,
			Role:   role,
		}, 15*time.Minute)
		if err != nil {
			t.Fatalf("SignAccessToken: %v", err)
		}
		return tok
	}

	doctorTok := issueTok(seed.DoctorUserID, "840315301294", auth.RoleDoctor)
	patientTok := issueTok(seed.PatientUserID, "981105303419", auth.RolePatient)
	childTok := issueTok(seed.ChildUserID, "150510500112", auth.RolePatient)
	adminTok := issueTok(seed.AdminUserID, "790510300182", auth.RoleAdmin)

	doReq := func(method, path, tok string, body any) *http.Response {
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
		return resp
	}

	// 1. Patient cannot create prescription -> 403.
	formID := uuid.MustParse("20000000-0000-0000-0000-000000000015")
	createBody := prescriptions.CreatePrescriptionRequest{
		PatientIIN:    "981105303419",
		DiagnosisCode: "J18.9",
		ValidDays:     14,
		Notes:         "Take with food",
		Items: []prescriptions.CreatePrescriptionItemRequest{
			{
				MedicineFormID:     formID,
				DosageValue:        500,
				DosageUnit:         "mg",
				Frequency:          "2x/day",
				DurationDays:       5,
				QuantityPrescribed: 10,
				InstructionText:    "After meal",
			},
		},
	}
	respForbiddenCreate := doReq(http.MethodPost, "/api/v1/prescriptions", patientTok, createBody)
	respForbiddenCreate.Body.Close()
	if respForbiddenCreate.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for patient creating prescription, got %d", respForbiddenCreate.StatusCode)
	}

	// 2. Doctor creates draft prescription -> 201 + audit prescription:created.
	respCreate := doReq(http.MethodPost, "/api/v1/prescriptions", doctorTok, createBody)
	defer respCreate.Body.Close()
	if respCreate.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on create prescription, got %d", respCreate.StatusCode)
	}
	var created prescriptions.PrescriptionDetailDTO
	if err := json.NewDecoder(respCreate.Body).Decode(&created); err != nil {
		t.Fatalf("decode created rx: %v", err)
	}
	if created.Status != "draft" || len(created.Items) != 1 || created.PatientIIN != "981105303419" {
		t.Fatalf("unexpected created rx: %+v", created)
	}

	// 3. Role-scoped listing: doctor, admin, owning patient see 1; child patient sees 0 on /me/prescriptions.
	respMineOwner := doReq(http.MethodGet, "/api/v1/me/prescriptions", patientTok, nil)
	defer respMineOwner.Body.Close()
	var mineOwner prescriptions.PrescriptionListResponse
	if err := json.NewDecoder(respMineOwner.Body).Decode(&mineOwner); err != nil {
		t.Fatalf("decode mineOwner: %v", err)
	}
	if mineOwner.Total != 1 || len(mineOwner.Prescriptions) != 1 {
		t.Fatalf("expected 1 prescription for owner, got %+v", mineOwner)
	}

	respMineChild := doReq(http.MethodGet, "/api/v1/me/prescriptions", childTok, nil)
	defer respMineChild.Body.Close()
	var mineChild prescriptions.PrescriptionListResponse
	if err := json.NewDecoder(respMineChild.Body).Decode(&mineChild); err != nil {
		t.Fatalf("decode mineChild: %v", err)
	}
	if mineChild.Total != 0 {
		t.Fatalf("expected 0 prescriptions for child, got %d", mineChild.Total)
	}

	respAdminList := doReq(http.MethodGet, "/api/v1/prescriptions?status=draft&patient_iin=981105303419", adminTok, nil)
	defer respAdminList.Body.Close()
	var adminList prescriptions.PrescriptionListResponse
	_ = json.NewDecoder(respAdminList.Body).Decode(&adminList)
	if adminList.Total != 1 {
		t.Fatalf("expected 1 draft rx in admin list, got %d", adminList.Total)
	}

	for _, q := range []string{"limit=abc", "limit=0", "offset=-1", "status=unknown"} {
		respBad := doReq(http.MethodGet, "/api/v1/prescriptions?"+q, adminTok, nil)
		respBad.Body.Close()
		if respBad.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for /prescriptions?%s, got %d", q, respBad.StatusCode)
		}
		respBadMine := doReq(http.MethodGet, "/api/v1/me/prescriptions?"+q, patientTok, nil)
		respBadMine.Body.Close()
		if respBadMine.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for /me/prescriptions?%s, got %d", q, respBadMine.StatusCode)
		}
	}

	// 4. GET /prescriptions/{id}: owner -> 200; cross-patient -> 403 + auth:forbidden in audit_logs.
	respOwnerDetail := doReq(http.MethodGet, "/api/v1/prescriptions/"+created.ID.String(), patientTok, nil)
	respOwnerDetail.Body.Close()
	if respOwnerDetail.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for owning patient detail, got %d", respOwnerDetail.StatusCode)
	}

	respCrossDetail := doReq(http.MethodGet, "/api/v1/prescriptions/"+created.ID.String(), childTok, nil)
	respCrossDetail.Body.Close()
	if respCrossDetail.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-patient detail read, got %d", respCrossDetail.StatusCode)
	}

	var forbiddenLogs int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE actor_id = $1 AND action = 'auth:forbidden' AND entity_type = 'prescription' AND entity_id = $2
	`, seed.ChildUserID, created.ID).Scan(&forbiddenLogs); err != nil {
		t.Fatalf("query forbidden audit: %v", err)
	}
	if forbiddenLogs != 1 {
		t.Fatalf("expected 1 auth:forbidden audit record, got %d", forbiddenLogs)
	}

	// 5. Cancel draft prescription -> 200 and live QR tokens expire; second cancel -> 409 Conflict.
	if _, err := pool.Exec(ctx, `
		INSERT INTO qr_tokens (prescription_item_id, token_hash, nonce, expires_at)
		VALUES ($1, 'cancel-test-token-hash', 'cancel-test-nonce', NOW() + INTERVAL '1 hour')
	`, created.Items[0].ID); err != nil {
		t.Fatalf("insert qr token: %v", err)
	}
	respCancel := doReq(http.MethodPatch, "/api/v1/prescriptions/"+created.ID.String()+"/cancel", doctorTok, prescriptions.CancelRequest{
		Reason: "Patient switched therapy",
	})
	defer respCancel.Body.Close()
	if respCancel.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on cancel, got %d", respCancel.StatusCode)
	}
	var cancelled prescriptions.PrescriptionDetailDTO
	_ = json.NewDecoder(respCancel.Body).Decode(&cancelled)
	if cancelled.Status != "cancelled" || cancelled.Items[0].Status != "cancelled" {
		t.Fatalf("expected cancelled statuses, got rx=%s item=%s", cancelled.Status, cancelled.Items[0].Status)
	}

	var liveTokens int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM qr_tokens WHERE prescription_item_id = $1 AND expires_at > NOW()
	`, created.Items[0].ID).Scan(&liveTokens); err != nil {
		t.Fatalf("count live qr tokens: %v", err)
	}
	if liveTokens != 0 {
		t.Fatalf("expected QR tokens to expire on cancel, got %d live", liveTokens)
	}

	respDoubleCancel := doReq(http.MethodPatch, "/api/v1/prescriptions/"+created.ID.String()+"/cancel", doctorTok, prescriptions.CancelRequest{
		Reason: "Already cancelled",
	})
	respDoubleCancel.Body.Close()
	if respDoubleCancel.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on double cancel, got %d", respDoubleCancel.StatusCode)
	}

	chainRes, err := auditLogger.VerifyChain(ctx, pool)
	if err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
	if !chainRes.Valid {
		t.Fatalf("expected valid audit chain, got %+v", chainRes)
	}

	// 6. B-01: Creating prescription with allergen (Amoxicillin for patient 981105303419) -> 422 CDS_BLOCKED.
	amoxFormID := uuid.MustParse("20000000-0000-0000-0000-000000000001")
	allergyBody := createBody
	allergyBody.Items = []prescriptions.CreatePrescriptionItemRequest{{
		MedicineFormID:     amoxFormID,
		DosageValue:        500,
		DosageUnit:         "mg",
		Frequency:          "2x/day",
		DurationDays:       7,
		QuantityPrescribed: 14,
	}}
	respAllergy := doReq(http.MethodPost, "/api/v1/prescriptions", doctorTok, allergyBody)
	respAllergy.Body.Close()
	if respAllergy.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 CDS_BLOCKED for allergic prescription, got %d", respAllergy.StatusCode)
	}

	// 7. B-11: Too-long frequency (>100) returns 400, not 500.
	longFreqBody := createBody
	longFreqBody.Items = []prescriptions.CreatePrescriptionItemRequest{{
		MedicineFormID:     formID,
		DosageValue:        500,
		DosageUnit:         "mg",
		Frequency:          string(make([]byte, 105)),
		DurationDays:       5,
		QuantityPrescribed: 10,
	}}
	respLongFreq := doReq(http.MethodPost, "/api/v1/prescriptions", doctorTok, longFreqBody)
	respLongFreq.Body.Close()
	if respLongFreq.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for frequency >100 chars, got %d", respLongFreq.StatusCode)
	}

	// 8. B-04 & B-17: Justification persisted on create; empty cancel reason returns 400.
	justBody := createBody
	justBody.Justification = "Clinically justified override"
	respJust := doReq(http.MethodPost, "/api/v1/prescriptions", doctorTok, justBody)
	var withJust prescriptions.PrescriptionDetailDTO
	_ = json.NewDecoder(respJust.Body).Decode(&withJust)
	respJust.Body.Close()
	if respJust.StatusCode != http.StatusCreated || withJust.Justification != "Clinically justified override" {
		t.Fatalf("expected justification persisted, got status=%d rx=%+v", respJust.StatusCode, withJust)
	}
	respEmptyCancel := doReq(http.MethodPatch, "/api/v1/prescriptions/"+withJust.ID.String()+"/cancel", doctorTok, map[string]any{})
	respEmptyCancel.Body.Close()
	if respEmptyCancel.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on cancel with empty reason, got %d", respEmptyCancel.StatusCode)
	}

	// 9. B-31: Expired draft cannot be signed -> 409 Conflict.
	if _, err := pool.Exec(ctx, `UPDATE prescriptions SET valid_until = NOW() - INTERVAL '1 hour' WHERE id = $1`, withJust.ID); err != nil {
		t.Fatalf("backdate valid_until: %v", err)
	}
	canPayload, err := rxSvc.GetCanonical(ctx, withJust.ID, auth.ActorContext{UserID: seed.DoctorUserID, IIN: "840315301294", Role: auth.RoleDoctor})
	if err != nil {
		t.Fatalf("GetCanonical: %v", err)
	}
	expiredCMS, err := pki.CreateTestEnvelope("query-test-secret", "840315301294", "DOC-CERT-1", canPayload.CanonicalJSON)
	if err != nil {
		t.Fatalf("CreateTestEnvelope: %v", err)
	}
	respSignExp := doReq(http.MethodPost, "/api/v1/prescriptions/"+withJust.ID.String()+"/sign", doctorTok, map[string]string{"cms_signature": expiredCMS})
	respSignExp.Body.Close()
	if respSignExp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 signing expired draft, got %d", respSignExp.StatusCode)
	}

	// 10. B-06: Overdue active prescription transitions to expired when listed.
	if _, err := pool.Exec(ctx, `UPDATE prescriptions SET status = 'active', valid_until = NOW() - INTERVAL '2 hours' WHERE id = $1`, withJust.ID); err != nil {
		t.Fatalf("set active overdue: %v", err)
	}
	respExpList := doReq(http.MethodGet, "/api/v1/prescriptions?status=expired", adminTok, nil)
	var expList prescriptions.PrescriptionListResponse
	_ = json.NewDecoder(respExpList.Body).Decode(&expList)
	respExpList.Body.Close()
	if respExpList.StatusCode != http.StatusOK || expList.Total != 1 {
		t.Fatalf("expected 1 expired prescription after lazy expiry, got status=%d total=%d", respExpList.StatusCode, expList.Total)
	}
}
