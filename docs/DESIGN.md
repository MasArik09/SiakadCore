# System Design & Technical Specification: SiakadCore

**Referensi:** [PRD (`docs/PRD.md`)](./PRD.md) (v1.1) · [Execution Roadmap (`docs/ROADMAP.md`)](./ROADMAP.md)  
**Arsitektur:** Modular Monolith (Go API Server + Go Asynq Worker + Next.js Frontend)  
**Database & Cache:** PostgreSQL 16 (`FORCE ROW LEVEL SECURITY`) + Redis 7

---

## 1. Struktur Direktori (Modular Monolith)

Untuk menjaga batas antar-modul tetap tegas tanpa memisahkannya menjadi *microservice*, kode *backend* Go diorganisasi berdasarkan domain bisnis (`internal/modules`). Komunikasi lintas modul hanya diperbolehkan melalui *interface* kontrak yang diekspos masing-masing modul.

```text
siakadcore/
├── README.md                   # Ringkasan arsitektur, quickstart, & status benchmark
├── .env.example                # Templat konfigurasi lokal & override port
├── docker-compose.yml          # PostgreSQL 16, Redis 7, Bootstrap, API, Worker, Frontend + transcripts_data volume
├── Makefile                    # Shortcut: up, migrate-up, seed, seed-loadtest, loadtest, loadtest-webhook, test
├── docs/
│   ├── PRD.md                  # Product Requirements Document
│   ├── DESIGN.md               # System Design & Technical Specification (dokumen ini)
│   └── ROADMAP.md              # Task Breakdown & Execution Roadmap
├── backend/
│   ├── cmd/
│   │   ├── api/main.go         # Entrypoint HTTP Server (Fiber)
│   │   ├── worker/main.go      # Entrypoint Background Worker (Asynq + Cron Scheduler)
│   │   ├── migrate/main.go     # Runner golang-migrate
│   │   ├── seed/main.go        # Seeder 2 kampus demo (kampus-a, kampus-b)
│   │   └── seed-loadtest/main.go # Seeder 500 mahasiswa sintetis + 1 kelas kuota 40 + invoice UKT PAID
│   ├── internal/
│   │   ├── platform/           # Infrastruktur bersama (config, db/rls, redis, auth, middleware, crypto)
│   │   └── modules/
│   │       ├── tenant/         # Provisioning kampus & metadata tenant
│   │       ├── identity/       # Auth JWT, RBAC/ABAC, One-Click Role Switcher
│   │       ├── academic/       # Academic terms, kurikulum versioning, mata kuliah, DAG prasyarat
│   │       ├── enrollment/     # Mesin KRS high-concurrency (Redis Lua + FOR UPDATE + IPS SKS limit)
│   │       ├── billing/        # Immutable append-only ledger, PaymentProvider adapter & Mock Simulator
│   │       └── grading/        # State machine nilai, immutable audit log, transkrip PDF Ed25519
│   └── migrations/             # File SQL migrasi (golang-migrate)
├── frontend/                   # Next.js 15 (App Router, TypeScript, Tailwind CSS v4, TanStack Query v5)
└── loadtest/                   # Skrip Grafana k6 (krs_race.js & webhook_idempotency.js)
```

---

## 2. Skema Basis Data (PostgreSQL 16)

Seluruh tabel operasional wajib memiliki kolom `tenant_id UUID NOT NULL` agar dapat diisolasi oleh kebijakan PostgreSQL Row-Level Security (`ENABLE` + `FORCE ROW LEVEL SECURITY`).

### A. Modul Tenant & Identity (`000001` + hardening `000003`)

```sql
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) UNIQUE NOT NULL,        -- misal: 'kampus-a', 'kampus-b'
    name VARCHAR(255) NOT NULL,
    public_key_ed25519 TEXT NOT NULL,        -- untuk verifikasi publik transkrip QR
    encrypted_private_key TEXT NOT NULL,     -- AES-256-GCM untuk penandatanganan PDF di worker
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    email VARCHAR(255) NOT NULL,
    full_name VARCHAR(255) NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role VARCHAR(30) NOT NULL CHECK (role IN ('super_admin', 'admin_kampus', 'admin_prodi', 'dosen', 'mahasiswa')),
    program_study_id UUID,                   -- atribut ABAC untuk admin_prodi / dosen / mahasiswa
    advisor_id UUID REFERENCES users(id) ON DELETE SET NULL, -- atribut ABAC: dosen wali mahasiswa
    nim VARCHAR(30),                         -- Nomor Induk Mahasiswa (kanonis untuk transkrip)
    curriculum_version_id UUID,              -- versi kurikulum angkatan mahasiswa (FK ke curriculum_versions)
    last_ips NUMERIC(3,2) CHECK (last_ips IS NULL OR (last_ips >= 0.00 AND last_ips <= 4.00)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, email)
);

CREATE UNIQUE INDEX idx_users_tenant_nim
    ON users (tenant_id, nim)
    WHERE nim IS NOT NULL;
```

### B. Modul Academic, Terms & Curriculum Versioning (DAG) (`000002` + `000003`)

```sql
CREATE TABLE academic_terms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,               -- misal: '2026-GANJIL'
    name VARCHAR(100) NOT NULL,              -- misal: 'Semester Ganjil 2026/2027'
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

-- Maksimal 1 semester aktif per tenant pada satu waktu
CREATE UNIQUE INDEX idx_academic_terms_single_active
    ON academic_terms (tenant_id)
    WHERE is_active = TRUE;

CREATE TABLE curriculum_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    program_study_id UUID NOT NULL,
    name VARCHAR(100) NOT NULL,              -- misal: 'Kurikulum 2026 — Teknik Informatika'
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

-- Relasi Directed Acyclic Graph (DAG) untuk prasyarat mata kuliah
CREATE TABLE course_prerequisites (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    prerequisite_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    min_grade_point NUMERIC(3,2) NOT NULL DEFAULT 2.00 CHECK (min_grade_point >= 0.00 AND min_grade_point <= 4.00),
    PRIMARY KEY (tenant_id, course_id, prerequisite_course_id),
    CHECK (course_id <> prerequisite_course_id)
);

-- Pemetaan mata kuliah lama ke baru jika kurikulum berubah
CREATE TABLE course_equivalencies (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    old_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    new_course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    PRIMARY KEY (tenant_id, old_course_id, new_course_id),
    CHECK (old_course_id <> new_course_id)
);
```

### C. Modul High-Concurrency KRS (`enrollment`) (`000002` + `000003`)

```sql
CREATE TABLE class_sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    term_id UUID NOT NULL,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    lecturer_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    section_code VARCHAR(10) NOT NULL,       -- misal: 'IF-A'
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    quota INT NOT NULL CHECK (quota > 0),
    enrolled_count INT NOT NULL DEFAULT 0 CHECK (enrolled_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (enrolled_count <= quota),         -- pengaman terakhir di level database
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
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Partial unique index: mencegah pendaftaran ganda aktif namun mengizinkan retake kelas yang berstatus DROPPED
CREATE UNIQUE INDEX idx_enrollments_active_student_section
    ON enrollments (tenant_id, student_id, class_section_id)
    WHERE status <> 'DROPPED';

-- Acuan kelulusan mata kuliah untuk validasi DAG (disinkronkan otomatis dari grades saat LOCKED_ACADEMIC di Fase 4)
CREATE TABLE student_completed_courses (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    grade_point NUMERIC(3,2) NOT NULL CHECK (grade_point >= 0.00 AND grade_point <= 4.00),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, student_id, course_id)
);
```

### D. Modul Billing & Database-Enforced Append-Only Ledger (Fase 3)

```sql
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    term_id UUID NOT NULL REFERENCES academic_terms(id) ON DELETE RESTRICT,
    total_amount BIGINT NOT NULL CHECK (total_amount > 0),
    status VARCHAR(30) NOT NULL DEFAULT 'UNPAID'
        CHECK (status IN ('UNPAID', 'PAID', 'EXPIRED', 'LATE_PAYMENT_REVIEW')),
    provider_va_number VARCHAR(100),
    expires_at TIMESTAMPTZ NOT NULL,
    version INT NOT NULL DEFAULT 1,          -- optimistic locking untuk race condition expiry
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, student_id, term_id)  -- 1 tagihan UKT kanonis per mahasiswa per semester
);

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entry_type VARCHAR(20) NOT NULL CHECK (entry_type IN ('DEBIT', 'CREDIT', 'REVERSAL')),
    amount BIGINT NOT NULL CHECK (amount > 0),
    provider_tx_id VARCHAR(120),             -- kunci idempotensi webhook
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Mencegah saldo ganda saat webhook dikirim ulang berkali-kali
CREATE UNIQUE INDEX idx_ledger_idempotency
    ON ledger_entries (tenant_id, provider_tx_id)
    WHERE provider_tx_id IS NOT NULL;

-- Defense-in-depth Immutability:
-- 1. Role siakad_app_user HANYA diberi GRANT SELECT, INSERT (tanpa UPDATE/DELETE) pada ledger_entries.
-- 2. Trigger prevent_append_only_mutation() menolak UPDATE dan DELETE di level mesin database.
```

### E. Modul Grading, Immutable Audit Log & Transcript (Fase 4)

```sql
CREATE TABLE grades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    enrollment_id UUID UNIQUE NOT NULL REFERENCES enrollments(id) ON DELETE CASCADE,
    numeric_score NUMERIC(5,2) CHECK (numeric_score >= 0 AND numeric_score <= 100),
    letter_grade VARCHAR(5),
    grade_point NUMERIC(3,2) CHECK (grade_point >= 0 AND grade_point <= 4.00),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED_PRODI', 'LOCKED_ACADEMIC', 'GRADE_REVISION_REQUEST')),
    revision_reason TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    entity_type VARCHAR(50) NOT NULL,        -- misal: 'grade', 'invoice'
    entity_id UUID NOT NULL,
    action VARCHAR(50) NOT NULL,
    before_state JSONB,
    after_state JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Sama seperti ledger_entries: siakad_app_user hanya mendapat GRANT SELECT, INSERT + trigger immutability.

CREATE TABLE transcript_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING'
        CHECK (status IN ('PROCESSING', 'COMPLETED', 'FAILED')),
    canonical_payload JSONB,                 -- snapshot terurut (NIM, kampus, daftar MK+nilai, IPK)
    payload_hash VARCHAR(64),                -- SHA-256 hex dari canonical_payload
    signature_ed25519 TEXT,                  -- base64 signature Ed25519
    file_path TEXT,                          -- path relatif/absolut pada shared volume transcripts_data
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);
```

---

## 3. Mekanisme Isolasi Multi-Tenant (PostgreSQL RLS) & Konteks Tanpa JWT

Setiap tabel operasional mengaktifkan RLS agar basis data menolak akses lintas kampus secara otomatis:

```sql
ALTER TABLE enrollments ENABLE ROW LEVEL SECURITY;
ALTER TABLE enrollments FORCE ROW LEVEL SECURITY;

CREATE POLICY enrollments_tenant_isolation ON enrollments
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);
```

### Aturan Wajib di Kode Go (`internal/platform/db`)
* Aplikasi (`api` & `worker`) **tidak boleh** menggunakan role `superuser` atau `BYPASSRLS` PostgreSQL; startup wajib memverifikasi via `db.VerifyNonSuperuser`.
* Setiap eksekusi *service* dibungkus dalam *helper* `WithTenantTx(ctx, pool, tenantID, func(tx pgx.Tx) error)`:
  1. Membuka transaksi (`pool.BeginTx(ctx, pgx.TxOptions{})`).
  2. Menjalankan `SELECT set_config('app.current_tenant_id', $1, true)` (`SET LOCAL`) sehingga variabel otomatis terhapus begitu transaksi selesai/dikembalikan ke *connection pool*.
  3. Menjalankan logika bisnis dan melakukan `COMMIT` atau `ROLLBACK`.

### Protokol Resolusi Konteks RLS pada Entrypoint Tanpa JWT
Karena `siakad_app_user` tunduk pada `FORCE ROW LEVEL SECURITY`, tiga jalur tanpa JWT wajib mengikuti pola resolusi tenant yang aman:

1. **Webhook Pembayaran (`POST /api/v1/webhooks/payment`)**:
   * *Handler* membaca `rawBody` dan memverifikasi header `X-Payment-Signature` (**HMAC-SHA256**) via `PaymentProvider.VerifyWebhook` **sebelum** menyentuh database.
   * Payload kanonis yang ditandatangani wajib memuat `tenant_id` (UUID). Setelah tanda tangan tervalidasi secara kriptografis, `tenant_id` diteruskan ke `db.WithTenantTx` — sehingga pemalsuan `tenant_id` mustahil tanpa *webhook secret*.
2. **Background Cron Worker (`cmd/worker` — Expiry Tagihan)**:
   * *Worker* memanggil fungsi sempit `SECURITY DEFINER` `list_active_tenants()` (yang hanya mengembalikan `id, code, name, is_active`) lalu mengiterasi setiap `tenant.ID` ke dalam transaksi terpisah `db.WithTenantTx(ctx, pool, tenant.ID, ...)` untuk menandai tagihan kedaluwarsa.
3. **Verifikasi Transkrip Publik (`GET /api/v1/verify/:job_id`)**:
   * Menggunakan fungsi read-only sempit `SECURITY DEFINER` `get_public_transcript_verification(p_job_id UUID)` (pola yang sama dengan `lookup_tenant_by_code` di migrasi `000001`). Fungsi ini hanya mengembalikan kolom verifikasi publik (`job_id`, `tenant_id`, `tenant_code`, `tenant_name`, `public_key_ed25519`, `student_id`, `status`, `canonical_payload`, `payload_hash`, `signature_ed25519`, `created_at`) dan **tidak pernah** mengekspose `encrypted_private_key`. Setelah `tenant_id` diperoleh, *live tamper check* dijalankan di dalam `db.WithTenantTx(ctx, pool, tenantID, ...)`.

---

## 4. Desain Konkurensi & Algoritma Inti

### A. Hybrid KRS Engine (Redis Lua + PostgreSQL `FOR UPDATE`)

Saat mahasiswa mengirim daftar `class_section_ids` dalam satu transaksi KRS:

1. **Validasi Pra-Kunci:**
   * Cek status lunas UKT pada semester target (`invoices.status = 'PAID'`, diaktifkan di Fase 3).
   * Hitung batas maksimum SKS berdasarkan `users.last_ips` (`MaxCreditsForIPS`: `>=3.00 -> 24`, `2.50–2.99 -> 21`, `2.00–2.49 -> 18`, `<2.00 -> 15`, `NULL -> 24`).
   * Cek duplikasi mata kuliah/kelas aktif, kelulusan prasyarat DAG (beserta `course_equivalencies`), dan bentrok jadwal (`start_a < end_b AND start_b < end_a`).
2. **Deterministic Lock Ordering:** Urutkan array `class_section_ids` secara menaik (*ascending*) berdasarkan UUID (`SortAndDedupeIDs`) untuk mencegah *deadlock*.
3. **Redis Atomic Gatekeeper (Lua Script):** Untuk setiap kelas, eksekusi skrip Lua atomik di Redis:

   ```lua
   -- KEYS[1] = "krs:quota:{tenant_id}:{class_section_id}"
   local remaining = tonumber(redis.call("GET", KEYS[1]))
   if not remaining or remaining <= 0 then
       return 0
   end
   redis.call("DECR", KEYS[1])
   return 1
   ```

   Jika salah satu kelas mengembalikan `0`, kembalikan kuota kelas yang sempat terpotong di Redis lalu langsung balas `409 Conflict` tanpa menyentuh PostgreSQL.
4. **PostgreSQL Commit:** Buka transaksi `WithTenantTx`, kunci baris kelas sesuai urutan UUID menggunakan `SELECT id, quota, enrolled_count FROM class_sections WHERE id = ANY($1) ORDER BY id ASC FOR UPDATE`, sisipkan baris ke `enrollments`, dan naikkan `enrolled_count`.
5. **Compensating Rollback & Self-Healing Drop:** Jika transaksi PostgreSQL gagal karena alasan apa pun, jalankan `ReleaseBatch` (`INCR` dengan detached timeout 3 detik). Saat Dosen Wali melakukan `DROPPED`, transaksi PostgreSQL mengembalikan nilai `(quota - enrolled_count)` dan menyetel ulang counter Redis (`SET`) agar Redis selalu sinkron terhadap drift.

### B. Validator Prasyarat DAG (Algoritma Kahn)

Saat Admin Prodi/Kampus menambahkan relasi prasyarat `Prerequisite -> Course`, sistem mengunci baris `curriculum_versions` terkait (`FOR UPDATE`), memvalidasi kepemilikan ABAC `program_study_id` untuk `admin_prodi`, memuat graf prasyarat di memori, lalu menjalankan *Topological Sort* (Algoritma Kahn). Jika jumlah simpul yang diproses lebih kecil dari total simpul mata kuliah, terdapat siklus (*circular dependency*) dan permintaan ditolak dengan `422 Unprocessable Entity`.

### C. Idempotensi Webhook & Optimistic CAS Retry Loop (Expiry vs Payment — Fase 3)

Saat `POST /api/v1/webhooks/payment` menerima payload sah (HMAC-SHA256 valid):

1. Buka `WithTenantTx(ctx, pool, payload.TenantID, ...)` (dengan retry maksimum 3 kali jika terjadi *optimistic version conflict*).
2. Cek idempotensi: `SELECT id FROM ledger_entries WHERE provider_tx_id = $1`. Jika sudah ada, langsung kembalikan `200 OK` (`idempotent: true`) tanpa menulis baris baru.
3. Baca `(status, total_amount, student_id, version)` dari `invoices WHERE id = $1`.
4. Tentukan status tujuan berdasarkan kondisi terkini:
   * Jika `status == 'UNPAID'`: target status = `PAID`.
   * Jika `status == 'EXPIRED'`: target status = `LATE_PAYMENT_REVIEW` (dana tetap tercatat!).
   * Jika `status == 'PAID'` atau `'LATE_PAYMENT_REVIEW'`: tagihan sudah diproses sebelumnya (balas `200 OK` idempoten / catat review bila `provider_tx_id` berbeda).
5. Eksekusi `INSERT INTO ledger_entries (..., entry_type='CREDIT', provider_tx_id=$txID)` — jika terkena `23505` pada `idx_ledger_idempotency` akibat 2 request paralel menembus cek langkah 2 di milidetik yang sama, tangkap error, rollback transaksi, dan kembalikan `200 OK` (`idempotent: true`).
6. Eksekusi *Compare-And-Swap*: `UPDATE invoices SET status = $nextStatus, version = version + 1 WHERE id = $1 AND version = $expectedVersion`.
   * Jika `RowsAffected == 0` (berarti Cron Worker tepat baru saja menaikkan `version` menjadi `EXPIRED`), rollback transaksi ini dan ulangi dari langkah 1 (pada percobaan ke-2, status terbaca `EXPIRED` dengan `version` baru sehingga otomatis bertransisi aman ke `LATE_PAYMENT_REVIEW`!).

Sementara itu, Cron Worker menggunakan query kondisional `UPDATE invoices SET status = 'EXPIRED', version = version + 1 WHERE id = $1 AND status = 'UNPAID' AND version = $2` sehingga tidak pernah menimpa tagihan yang baru saja berubah menjadi `PAID`.

---

## 5. Kontrak API Utama (RESTful)

Seluruh *endpoint* di bawah `/api/v1` (kecuali `/auth/login`, `/auth/refresh`, `/auth/demo-*`, `/verify/*`, dan `/webhooks/*`) mewajibkan header `Authorization: Bearer <access_token>`. Jika `X-Tenant-Code` turut dikirim, nilainya wajib cocok dengan klaim `tenant_code` JWT (`403 Forbidden`).

| Modul | Method & Endpoint | Akses / Guard | Fungsi Utama |
| :--- | :--- | :--- | :--- |
| **Auth & Demo** | `POST /api/v1/auth/login` | Publik | Login standar mengembalikan Access & Refresh Token (berisi `program_study_id`). |
| | `POST /api/v1/auth/demo-switch` | Publik (Demo Mode) | *One-Click Role Switcher* untuk berpindah peran & kampus demo. |
| **Academic** | `GET /api/v1/terms` | Authenticated | Daftar semester akademik beserta penanda semester aktif (`is_active`). |
| | `POST /api/v1/curriculums/:id/prerequisites` | Admin + ABAC Prodi | Menambah prasyarat mata kuliah (memicu validasi siklus DAG). |
| | `GET /api/v1/classes` | Authenticated | Daftar kelas terbuka beserta sisa kuota *real-time*. |
| **Enrollment** | `POST /api/v1/krs/submit` | Mahasiswa | Mengajukan paket KRS (UKT lunas + SKS berbasis IPS + DAG + Redis Lua + `FOR UPDATE`). |
| | `PATCH /api/v1/krs/:id/approve` | Dosen Wali (ABAC) | Persetujuan (`APPROVED`) atau batal (`DROPPED` + *self-healing* kuota Redis). |
| **Billing** | `GET /api/v1/invoices/my` | Mahasiswa | Daftar tagihan UKT beserta saldo terhitung dari agregasi `ledger_entries`. |
| | `POST /api/v1/invoices` | Admin Kampus | Menerbitkan tagihan UKT baru + menulis baris `DEBIT` di buku besar. |
| | `POST /api/v1/webhooks/payment` | Publik (HMAC-SHA256) | Menerima notifikasi pembayaran (verifikasi HMAC, idempotensi, & CAS loop). |
| | `POST /api/v1/simulator/payment-actions` | Authenticated (Demo) | Panel Simulator Lokal (bayar sukses, 5x duplikat, *expired*, *bad signature*, reset `UNPAID`). |
| **Grading** | `PATCH /api/v1/grades/:id/transition` | Dosen / Admin (ABAC) | Transisi status nilai (`DRAFT` -> `SUBMITTED` -> `APPROVED_PRODI` -> `LOCKED_ACADEMIC` <-> `GRADE_REVISION_REQUEST`) + tulis `audit_logs` & sinkron `student_completed_courses`. |
| | `GET /api/v1/audit-logs` | Admin Kampus/Prodi | Riwayat *immutable audit log* perubahan nilai & tagihan. |
| **Transcript** | `POST /api/v1/transcripts/generate` | Mahasiswa | Mengantrekan tugas cetak PDF ke `Asynq` (mengembalikan `202 Accepted`). |
| | `GET /api/v1/transcripts` | Mahasiswa | Daftar riwayat *job* cetak transkrip beserta status (`PROCESSING` / `COMPLETED` / `FAILED`). |
| | `GET /api/v1/transcripts/:job_id/download` | Mahasiswa (ABAC) | Mengunduh berkas PDF bertanda tangan dari shared volume `transcripts_data`. |
| | `GET /api/v1/verify/:job_id` | Publik | Verifikasi ganda (Ed25519 atas `canonical_payload` + *live tamper check* tabel `grades`). |

---

## 6. Alur Verifikasi Kriptografi Transkrip PDF (Ed25519) & Shared Volume

1. Container `siakadcore-api` dan `siakadcore-worker` berbagi Docker named volume `transcripts_data` yang di-mount pada `/var/lib/siakadcore/transcripts` (`TRANSCRIPT_STORAGE_DIR`).
2. Mahasiswa memanggil `POST /api/v1/transcripts/generate` -> API membuat baris di `transcript_jobs` (`PROCESSING`) dan mengirim *job* `{tenant_id, job_id, student_id}` ke Redis `Asynq`, lalu langsung membalas `202 Accepted`.
3. *Worker* membuka `WithTenantTx(tenant_id)`, mengambil seluruh nilai mahasiswa berstatus `LOCKED_ACADEMIC`, menyusun objek kanonis terurut (`nim`, `student_name`, `tenant_code`, daftar `{course_code, course_name, credits, letter_grade, grade_point}` terurut berdasarkan `course_code`, serta `gpa` & `total_credits`), melakukan serialisasi JSON deterministik, lalu menghitung `payload_hash = SHA-256(canonical_json)`.
4. *Worker* mendekripsi `tenants.encrypted_private_key` (AES-256-GCM via `crypto.DecryptTenantPrivateKey`), menandatangani `payload_hash` dengan **Ed25519**, menghasilkan berkas PDF berisi QR Code ke `http://localhost:3000/verify/{job_id}?sig={signature_base64}` di `TRANSCRIPT_STORAGE_DIR`, lalu memperbarui `transcript_jobs` (`status='COMPLETED'`, `canonical_payload`, `payload_hash`, `signature_ed25519`, `file_path`).
5. Saat pihak luar (HRD/kampus lain) membuka `/verify/{job_id}?sig=...`, endpoint `GET /api/v1/verify/:job_id` menjalankan **Dual Verification**:
   * **Check 1 (Cryptographic Signature Check):** Hitung ulang `SHA-256(canonical_payload)` dari snapshot lalu verifikasi `ed25519.Verify(public_key_ed25519, computed_hash, sig)`. Mengembalikan rincian nilai kanonis yang tertanda tangan untuk dicocokkan dengan berkas PDF fisik/digital.
   * **Check 2 (Live Database Tamper Detection):** Hitung ulang kanonis `SHA-256` dari baris `grades` (`LOCKED_ACADEMIC`) mahasiswa saat ini di PostgreSQL. Jika berbeda dari `payload_hash` yang ditandatangani (misalnya ada manipulasi nilai ilegal di database), status verifikasi langsung ditandai **`TAMPERED_OR_OUTDATED`** secara otomatis.
