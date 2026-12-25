package admin_test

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
	"github.com/xjam-byte/erx-platform/backend/internal/admin"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/seed"
	"github.com/xjam-byte/erx-platform/backend/internal/testutil"
)

const adminTestJWTKey = "admin-test-jwt-signing-key-32-chars"

func TestAdminUsersMedicationsAndAuditAPI(t *testing.T) {
	pool := testutil.SetupSeededDB(t)
	ctx := context.Background()
	auditLogger := audit.NewPGLoggerWithPool(pool)
	repo := admin.NewPGRepository(pool)
	svc := admin.NewService(repo, auditLogger, nil)
	h := admin.NewHandler(svc, auditLogger, nil)

	router := httpserver.NewRouter(httpserver.RouterDeps{
		AuthMiddleware: auth.RequireAuth(adminTestJWTKey),
		RegisterRoutes: func(r chi.Router) {
			h.RegisterRoutes(r)
		},
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	adminTok, err := auth.SignAccessToken(adminTestJWTKey, auth.ActorContext{
		UserID: seed.AdminUserID,
		IIN:    "790510300182",
		Role:   auth.RoleAdmin,
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("SignAccessToken admin: %v", err)
	}
	doctorTok, err := auth.SignAccessToken(adminTestJWTKey, auth.ActorContext{
		UserID: seed.DoctorUserID,
		IIN:    "840315301294",
		Role:   auth.RoleDoctor,
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("SignAccessToken doctor: %v", err)
	}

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

	// 1. Non-admin calling admin endpoint -> 403 + auth:forbidden audit record.
	respNonAdmin := doReq(http.MethodGet, "/api/v1/admin/users", doctorTok, nil)
	respNonAdmin.Body.Close()
	if respNonAdmin.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", respNonAdmin.StatusCode)
	}

	// 2. List seeded users with search filter.
	respList := doReq(http.MethodGet, "/api/v1/admin/users?q=840315301294", adminTok, nil)
	defer respList.Body.Close()
	if respList.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on list users, got %d", respList.StatusCode)
	}
	var userList admin.UserListResponse
	_ = json.NewDecoder(respList.Body).Decode(&userList)
	if userList.Total != 1 || len(userList.Users) != 1 {
		t.Fatalf("expected 1 matching user, got %+v", userList)
	}

	// 3. Create new user -> 201; duplicate IIN -> 409.
	newUserReq := admin.CreateUserRequest{
		IIN:       "910101300999",
		Phone:     "+77019991111",
		Email:     "new.pharm@demo.erx.kz",
		Password:  "SecurePass123!",
		FirstName: "Timur",
		LastName:  "Omarov",
		Roles:     []string{auth.RolePharmacist},
	}
	respNoProfile := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, newUserReq)
	respNoProfile.Body.Close()
	if respNoProfile.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 creating pharmacist without profile, got %d", respNoProfile.StatusCode)
	}

	newUserReq.PharmacistProfile = &admin.PharmacistProfileInput{
		PharmacyID:           seed.PharmacyOrgID,
		SpecialistCertNumber: "PH-CERT-0999",
	}
	respCreate := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, newUserReq)
	defer respCreate.Body.Close()
	if respCreate.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating user, got %d", respCreate.StatusCode)
	}
	var createdUser admin.AdminUserDTO
	_ = json.NewDecoder(respCreate.Body).Decode(&createdUser)
	if createdUser.ID == uuid.Nil || len(createdUser.Roles) != 1 || createdUser.Roles[0] != auth.RolePharmacist {
		t.Fatalf("unexpected created user: %+v", createdUser)
	}

	var pharmVerified bool
	if err := pool.QueryRow(ctx, `
		SELECT is_verified FROM pharmacist_profiles WHERE user_id = $1 AND pharmacy_id = $2
	`, createdUser.ID, seed.PharmacyOrgID).Scan(&pharmVerified); err != nil {
		t.Fatalf("expected pharmacist profile for created user: %v", err)
	}
	if !pharmVerified {
		t.Fatal("expected admin-created pharmacist profile to be verified")
	}

	patientReq := admin.CreateUserRequest{
		IIN:       "000101500777",
		Phone:     "+77019992222",
		Password:  "SecurePass123!",
		FirstName: "Aruzhan",
		LastName:  "Saparova",
		Roles:     []string{auth.RolePatient},
		PatientProfile: &admin.PatientProfileInput{
			DateOfBirth: "2000-01-01",
			Gender:      "female",
		},
	}
	respPatient := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, patientReq)
	if respPatient.StatusCode != http.StatusCreated {
		respPatient.Body.Close()
		t.Fatalf("expected 201 creating patient, got %d", respPatient.StatusCode)
	}
	var createdPatient admin.AdminUserDTO
	_ = json.NewDecoder(respPatient.Body).Decode(&createdPatient)
	respPatient.Body.Close()
	var patientProfiles int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM patient_profiles WHERE user_id = $1`, createdPatient.ID).Scan(&patientProfiles); err != nil {
		t.Fatalf("count patient profiles: %v", err)
	}
	if patientProfiles != 1 {
		t.Fatalf("expected patient profile for created patient, got %d", patientProfiles)
	}

	respDup := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, newUserReq)
	respDup.Body.Close()
	if respDup.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate IIN, got %d", respDup.StatusCode)
	}

	// Seed an active refresh token for createdUser, then deactivate and verify refresh token revocation.
	if _, err := pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, 'dummy-hash-for-revoke-check', $2)
	`, createdUser.ID, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("insert refresh token: %v", err)
	}

	respEmptyStatus := doReq(http.MethodPatch, "/api/v1/admin/users/"+createdUser.ID.String()+"/status", adminTok, map[string]any{})
	respEmptyStatus.Body.Close()
	if respEmptyStatus.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on status update without is_active, got %d", respEmptyStatus.StatusCode)
	}

	inactive := false
	respDeact := doReq(http.MethodPatch, "/api/v1/admin/users/"+createdUser.ID.String()+"/status", adminTok, admin.UpdateUserStatusRequest{IsActive: &inactive})
	respDeact.Body.Close()
	if respDeact.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on deactivate user, got %d", respDeact.StatusCode)
	}

	var revokedCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NOT NULL
	`, createdUser.ID).Scan(&revokedCount); err != nil {
		t.Fatalf("check revoked tokens: %v", err)
	}
	if revokedCount != 1 {
		t.Fatalf("expected refresh token revocation on deactivation, got %d", revokedCount)
	}

	// 4. Update user roles: missing doctor_profile -> 400 (B-23); with clinic_id + profile -> 200 (B-02, B-23).
	respRolesBad := doReq(http.MethodPatch, "/api/v1/admin/users/"+createdUser.ID.String()+"/roles", adminTok, admin.UpdateUserRolesRequest{
		Roles: []string{auth.RoleDoctor, auth.RoleAdmin},
	})
	respRolesBad.Body.Close()
	if respRolesBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 promoting user to doctor without profile, got %d", respRolesBad.StatusCode)
	}

	respRoles := doReq(http.MethodPatch, "/api/v1/admin/users/"+createdUser.ID.String()+"/roles", adminTok, admin.UpdateUserRolesRequest{
		Roles: []string{auth.RoleDoctor, auth.RoleAdmin},
		DoctorProfile: &admin.DoctorProfileInput{
			ClinicID:       seed.ClinicOrgID,
			LicenseNumber:  "KZ-DOC-NEW-999",
			Specialization: "General Practice",
		},
	})
	defer respRoles.Body.Close()
	if respRoles.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on update roles with profile, got %d", respRoles.StatusCode)
	}
	var roleUpdated admin.AdminUserDTO
	_ = json.NewDecoder(respRoles.Body).Decode(&roleUpdated)
	if len(roleUpdated.Roles) != 2 || roleUpdated.OrganizationName == "" || roleUpdated.LicenseNumber != "KZ-DOC-NEW-999" {
		t.Fatalf("expected 2 updated roles with org/license metadata, got %+v", roleUpdated)
	}

	// Verify B-03: GET /admin/organizations lists clinics and pharmacies.
	respOrgs := doReq(http.MethodGet, "/api/v1/admin/organizations?type=pharmacy", adminTok, nil)
	var orgList admin.OrganizationListResponse
	_ = json.NewDecoder(respOrgs.Body).Decode(&orgList)
	respOrgs.Body.Close()
	if respOrgs.StatusCode != http.StatusOK || orgList.Total != 1 || orgList.Organizations[0].OrgType != "pharmacy" {
		t.Fatalf("expected 1 pharmacy org, got status=%d res=%+v", respOrgs.StatusCode, orgList)
	}

	// Verify B-24: Admin cannot deactivate self -> 409 Conflict.
	respSelfBlock := doReq(http.MethodPatch, "/api/v1/admin/users/"+seed.AdminUserID.String()+"/status", adminTok, admin.UpdateUserStatusRequest{IsActive: &inactive})
	respSelfBlock.Body.Close()
	if respSelfBlock.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on self-deactivation, got %d", respSelfBlock.StatusCode)
	}

	// Verify B-18: Full name search ("Kassymov Aibek" / "Kassymov" + first name) finds seeded doctor.
	respFullName := doReq(http.MethodGet, "/api/v1/admin/users?q=Omarov+Timur", adminTok, nil)
	var fullNameRes admin.UserListResponse
	_ = json.NewDecoder(respFullName.Body).Decode(&fullNameRes)
	respFullName.Body.Close()
	if respFullName.StatusCode != http.StatusOK || fullNameRes.Total != 1 {
		t.Fatalf("expected full name search to return 1 user, got status=%d total=%d", respFullName.StatusCode, fullNameRes.Total)
	}

	// Verify B-19 & B-20: invalid phone / future DOB / >72-byte password -> 400.
	badUserReq := patientReq
	badUserReq.IIN = "010101500888"
	badUserReq.Phone = "not-a-phone"
	respBadPhone := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, badUserReq)
	respBadPhone.Body.Close()
	if respBadPhone.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid phone, got %d", respBadPhone.StatusCode)
	}
	badUserReq.Phone = "+77018889900"
	badUserReq.Password = string(make([]byte, 80))
	respBadPw := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, badUserReq)
	respBadPw.Body.Close()
	if respBadPw.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on >72 byte password, got %d", respBadPw.StatusCode)
	}
	badUserReq.Password = "SecurePass123!"
	badUserReq.PatientProfile.DateOfBirth = "2099-01-01"
	respBadDOB := doReq(http.MethodPost, "/api/v1/admin/users", adminTok, badUserReq)
	respBadDOB.Body.Close()
	if respBadDOB.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on future DOB, got %d", respBadDOB.StatusCode)
	}

	// 5. Create & update medication -> 201 and 200.
	respMedCreate := doReq(http.MethodPost, "/api/v1/admin/medications", adminTok, admin.CreateMedicationRequest{
		INNNameRU:    "Лоратадин",
		INNNameKZ:    "Лоратадин",
		INNNameEN:    "Loratadine",
		ATCCode:      "R06AX13",
		IsAntibiotic: false,
		Forms: []admin.MedicationFormInput{
			{
				FormType:        "tablet",
				DosageValue:     10,
				DosageUnit:      "mg",
				PackageQuantity: 10,
				Brands: []admin.MedicationBrandInput{
					{TradeName: "Claritin", Manufacturer: "Bayer", Country: "Switzerland", RegNumber: "RK-LS-5-009999"},
				},
			},
		},
	})
	defer respMedCreate.Body.Close()
	if respMedCreate.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on create medication, got %d", respMedCreate.StatusCode)
	}
	var createdMed admin.MedicationDTO
	_ = json.NewDecoder(respMedCreate.Body).Decode(&createdMed)
	if createdMed.ID == uuid.Nil || len(createdMed.Forms) != 1 || len(createdMed.Forms[0].Brands) != 1 {
		t.Fatalf("unexpected created med: %+v", createdMed)
	}

	newATC := "R06AX99"
	respMedPatch := doReq(http.MethodPatch, "/api/v1/admin/medications/"+createdMed.ID.String(), adminTok, admin.UpdateMedicationRequest{
		ATCCode: &newATC,
	})
	defer respMedPatch.Body.Close()
	if respMedPatch.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on patch medication, got %d", respMedPatch.StatusCode)
	}
	var patchedMed admin.MedicationDTO
	_ = json.NewDecoder(respMedPatch.Body).Decode(&patchedMed)
	if patchedMed.ATCCode != newATC {
		t.Fatalf("expected updated atc_code %s, got %s", newATC, patchedMed.ATCCode)
	}

	// Verify B-26: duplicate INN -> 409; empty INN patch -> 400; too-long ATC -> 400.
	respMedDup := doReq(http.MethodPost, "/api/v1/admin/medications", adminTok, admin.CreateMedicationRequest{
		INNNameRU: "Лоратадин",
		INNNameKZ: "Лоратадин",
		INNNameEN: "loratadine",
	})
	respMedDup.Body.Close()
	if respMedDup.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate medication INN, got %d", respMedDup.StatusCode)
	}
	emptyName := ""
	respEmptyMed := doReq(http.MethodPatch, "/api/v1/admin/medications/"+createdMed.ID.String(), adminTok, admin.UpdateMedicationRequest{
		INNNameEN: &emptyName,
	})
	respEmptyMed.Body.Close()
	if respEmptyMed.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty INN rename, got %d", respEmptyMed.StatusCode)
	}
	longATC := "A1234567890123456789012345"
	respLongATC := doReq(http.MethodPatch, "/api/v1/admin/medications/"+createdMed.ID.String(), adminTok, admin.UpdateMedicationRequest{
		ATCCode: &longATC,
	})
	respLongATC.Body.Close()
	if respLongATC.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on >20 char atc_code, got %d", respLongATC.StatusCode)
	}

	// Verify B-27: update existing form, hide it, and add a new trade brand to it.
	hide := false
	newDose := 20.0
	respFormPatch := doReq(http.MethodPatch, "/api/v1/admin/medications/"+createdMed.ID.String(), adminTok, admin.UpdateMedicationRequest{
		UpdateForms: []admin.UpdateMedicationFormInput{
			{
				ID:          createdMed.Forms[0].ID,
				DosageValue: &newDose,
				IsActive:    &hide,
				AddBrands: []admin.MedicationBrandInput{
					{TradeName: "Кларитин", Manufacturer: "Bayer", Country: "Switzerland", RegNumber: "RK-LS-5-019999"},
				},
			},
		},
	})
	var formPatched admin.MedicationDTO
	_ = json.NewDecoder(respFormPatch.Body).Decode(&formPatched)
	respFormPatch.Body.Close()
	if respFormPatch.StatusCode != http.StatusOK || formPatched.Forms[0].DosageValue != 20 || formPatched.Forms[0].IsActive || len(formPatched.Forms[0].Brands) != 2 {
		t.Fatalf("expected updated hidden form with 2 brands, got status=%d med=%+v", respFormPatch.StatusCode, formPatched)
	}

	// Verify B-29: audit payload for status update includes target iin.
	respStatusAudit := doReq(http.MethodGet, "/api/v1/admin/audit-logs?action=admin:user_status_updated&limit=5", adminTok, nil)
	var statusAudit admin.AuditLogListResponse
	_ = json.NewDecoder(respStatusAudit.Body).Decode(&statusAudit)
	respStatusAudit.Body.Close()
	if respStatusAudit.StatusCode != http.StatusOK || len(statusAudit.Logs) == 0 || !bytes.Contains(statusAudit.Logs[0].Payload, []byte(createdUser.IIN)) {
		t.Fatalf("expected target iin in status audit payload, got %+v", statusAudit.Logs)
	}

	// 6. Query audit logs and verify hash chain integrity via admin endpoints.
	respAudit := doReq(http.MethodGet, "/api/v1/admin/audit-logs?action=admin:user_created&limit=10", adminTok, nil)
	defer respAudit.Body.Close()
	if respAudit.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 querying audit logs, got %d", respAudit.StatusCode)
	}
	var auditRes admin.AuditLogListResponse
	_ = json.NewDecoder(respAudit.Body).Decode(&auditRes)
	if auditRes.Total != 2 || len(auditRes.Logs) != 2 {
		t.Fatalf("expected 2 admin:user_created logs, got %+v", auditRes)
	}

	today := time.Now().UTC().Format("2006-01-02")
	respToday := doReq(http.MethodGet, "/api/v1/admin/audit-logs?action=admin:user_created&from="+today+"&to="+today, adminTok, nil)
	defer respToday.Body.Close()
	if respToday.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 querying audit logs by date, got %d", respToday.StatusCode)
	}
	var todayRes admin.AuditLogListResponse
	_ = json.NewDecoder(respToday.Body).Decode(&todayRes)
	if todayRes.Total != 2 {
		t.Fatalf("expected date-only to= to include the whole day, got %d logs", todayRes.Total)
	}

	respVerify := doReq(http.MethodGet, "/api/v1/admin/audit-logs/verify", adminTok, nil)
	defer respVerify.Body.Close()
	if respVerify.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on audit verify, got %d", respVerify.StatusCode)
	}
	var verifyRes audit.ChainVerificationResult
	_ = json.NewDecoder(respVerify.Body).Decode(&verifyRes)
	if !verifyRes.Valid || verifyRes.CheckedCount < 5 {
		t.Fatalf("expected valid chain with >=5 records, got %+v", verifyRes)
	}
}
