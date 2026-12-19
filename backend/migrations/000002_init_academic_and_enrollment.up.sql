CREATE TABLE curriculum_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    program_study_id UUID NOT NULL,
    name VARCHAR(100) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, program_study_id, name)
);

CREATE TABLE courses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    curriculum_version_id UUID NOT NULL REFERENCES curriculum_versions(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(255) NOT NULL,
    credits INT NOT NULL CHECK (credits > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, curriculum_version_id, code)
);

CREATE TABLE course_prerequisites (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    prerequisite_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    min_grade_point NUMERIC(3,2) NOT NULL DEFAULT 2.00 CHECK (min_grade_point >= 0.00 AND min_grade_point <= 4.00),
    PRIMARY KEY (tenant_id, course_id, prerequisite_course_id),
    CHECK (course_id <> prerequisite_course_id)
);

CREATE TABLE course_equivalencies (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    old_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    new_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    PRIMARY KEY (tenant_id, old_course_id, new_course_id),
    CHECK (old_course_id <> new_course_id)
);

CREATE TABLE class_sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    term_id UUID NOT NULL,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    lecturer_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    section_code VARCHAR(10) NOT NULL,
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    quota INT NOT NULL CHECK (quota > 0),
    enrolled_count INT NOT NULL DEFAULT 0 CHECK (enrolled_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (enrolled_count <= quota),
    CHECK (start_time < end_time),
    UNIQUE (tenant_id, term_id, course_id, section_code)
);

CREATE TABLE enrollments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    class_section_id UUID NOT NULL REFERENCES class_sections(id) ON DELETE CASCADE,
    term_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING_APPROVAL' CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'DROPPED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, student_id, class_section_id)
);

-- Tracks completed courses and grade points for DAG prerequisite verification (bridged to grades in Fase 4).
CREATE TABLE student_completed_courses (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    grade_point NUMERIC(3,2) NOT NULL CHECK (grade_point >= 0.00 AND grade_point <= 4.00),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, student_id, course_id)
);

CREATE INDEX idx_curriculum_versions_tenant ON curriculum_versions (tenant_id);
CREATE INDEX idx_courses_tenant_curriculum ON courses (tenant_id, curriculum_version_id);
CREATE INDEX idx_course_prereqs_tenant_course ON course_prerequisites (tenant_id, course_id);
CREATE INDEX idx_class_sections_tenant_term ON class_sections (tenant_id, term_id);
CREATE INDEX idx_class_sections_course ON class_sections (course_id);
CREATE INDEX idx_enrollments_tenant_student_term ON enrollments (tenant_id, student_id, term_id);
CREATE INDEX idx_enrollments_tenant_section ON enrollments (tenant_id, class_section_id);
CREATE INDEX idx_completed_courses_tenant_student ON student_completed_courses (tenant_id, student_id);

-- Enforce PostgreSQL Row-Level Security on every Fase 2 table.
ALTER TABLE curriculum_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE curriculum_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY curriculum_versions_tenant_isolation ON curriculum_versions
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE courses ENABLE ROW LEVEL SECURITY;
ALTER TABLE courses FORCE ROW LEVEL SECURITY;
CREATE POLICY courses_tenant_isolation ON courses
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE course_prerequisites ENABLE ROW LEVEL SECURITY;
ALTER TABLE course_prerequisites FORCE ROW LEVEL SECURITY;
CREATE POLICY course_prerequisites_tenant_isolation ON course_prerequisites
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE course_equivalencies ENABLE ROW LEVEL SECURITY;
ALTER TABLE course_equivalencies FORCE ROW LEVEL SECURITY;
CREATE POLICY course_equivalencies_tenant_isolation ON course_equivalencies
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE class_sections ENABLE ROW LEVEL SECURITY;
ALTER TABLE class_sections FORCE ROW LEVEL SECURITY;
CREATE POLICY class_sections_tenant_isolation ON class_sections
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE enrollments ENABLE ROW LEVEL SECURITY;
ALTER TABLE enrollments FORCE ROW LEVEL SECURITY;
CREATE POLICY enrollments_tenant_isolation ON enrollments
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE student_completed_courses ENABLE ROW LEVEL SECURITY;
ALTER TABLE student_completed_courses FORCE ROW LEVEL SECURITY;
CREATE POLICY student_completed_courses_tenant_isolation ON student_completed_courses
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE
            curriculum_versions,
            courses,
            course_prerequisites,
            course_equivalencies,
            class_sections,
            enrollments,
            student_completed_courses
        TO siakad_app_user;
    END IF;
END
$$;
