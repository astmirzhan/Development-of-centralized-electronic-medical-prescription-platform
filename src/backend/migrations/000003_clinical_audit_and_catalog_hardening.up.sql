-- 000003_clinical_audit_and_catalog_hardening.up.sql
-- Adds prescription justification column (B-04), catalog soft-hide flags (B-27),
-- case-insensitive unique INN index (B-26), and audit_logs immutability trigger (B-30).
-- Keeps the schema at strictly 24 tables.

ALTER TABLE prescriptions
    ADD COLUMN IF NOT EXISTS justification TEXT;

ALTER TABLE medicines
    ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE medicine_forms
    ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;

CREATE UNIQUE INDEX IF NOT EXISTS uq_medicines_inn_en_lower
    ON medicines (LOWER(TRIM(inn_name_en)));

CREATE OR REPLACE FUNCTION prevent_audit_logs_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only: % operations are forbidden', TG_OP;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON audit_logs;

CREATE TRIGGER trg_audit_logs_immutable
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW
    EXECUTE FUNCTION prevent_audit_logs_mutation();
