DROP FUNCTION IF EXISTS get_public_transcript_verification(UUID);
DROP TABLE IF EXISTS transcript_jobs;
DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON audit_logs;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS grades;
