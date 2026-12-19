DROP INDEX IF EXISTS idx_enrollments_active_student_section;
ALTER TABLE enrollments
    ADD CONSTRAINT enrollments_tenant_id_student_id_class_section_id_key
    UNIQUE (tenant_id, student_id, class_section_id);

DROP INDEX IF EXISTS idx_users_tenant_nim;
ALTER TABLE users
    DROP COLUMN IF EXISTS last_ips,
    DROP COLUMN IF EXISTS curriculum_version_id,
    DROP COLUMN IF EXISTS nim;

DROP TABLE IF EXISTS academic_terms;
