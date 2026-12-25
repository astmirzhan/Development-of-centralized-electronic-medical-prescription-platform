-- 000003_clinical_audit_and_catalog_hardening.down.sql

DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON audit_logs;
DROP FUNCTION IF EXISTS prevent_audit_logs_mutation();
DROP INDEX IF EXISTS uq_medicines_inn_en_lower;

ALTER TABLE medicine_forms
    DROP COLUMN IF EXISTS is_active;

ALTER TABLE medicines
    DROP COLUMN IF EXISTS is_active;

ALTER TABLE prescriptions
    DROP COLUMN IF EXISTS justification;
