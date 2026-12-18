# System Design & Technical Specification: SiakadCore

**Referensi:** `PRD.md` (v1.0)\
**Arsitektur:** Modular Monolith (Go API Server + Go Asynq Worker + Next.js Frontend)\
**Database & Cache:** PostgreSQL 16 (RLS) + Redis 7

---

## 1. Struktur Direktori (Modular Monolith)

Untuk menjaga batas antar-modul tetap tegas tanpa memisahkannya menjadi *microservice*, kode *backend* Go diorganisasi berdasarkan domain bisnis (`internal/modules`). Komunikasi lintas modul hanya diperbolehkan melalui *interface* kontrak yang diekspos masing-masing modul.

```text
siakadcore/
├── docker-compose.yml          # PostgreSQL 16, Redis 7, API, Worker, Frontend
├── Makefile                    # Shortcut: migrate, seed, test, loadtest
├── backend/
│   ├── cmd/
│   │   ├── api/main.go         # Entrypoint HTTP Server (Fiber)
│   │   └── worker/main.go      # Entrypoint Background Worker (Asynq)
│   ├── internal/
│   │   ├── platform/           # Infrastruktur bersama (db, rls, redis, auth, crypto)
│   │   └── modules/
│   │       ├── tenant/         # Provisioning kampus & konfigurasi tenant
│   │       ├── identity/       # Auth JWT, RBAC/ABAC, One-Click Role Switcher
│   │       ├── academic/       # Kurikulum versioning, mata kuliah, DAG prasyarat
│   │       ├── enrollment/     # Mesin KRS high-concurrency (Redis Lua + FOR UPDATE)
│   │       ├── billing/        # Append-only ledger, PaymentProvider adapter & Mock
│   │       └── grading/        # State machine nilai, audit log, transkrip PDF Ed25519
│   └── migrations/             # File SQL migrasi (golang-migrate)
├── frontend/                   # Next.js (App Router, TypeScript, Tailwind, TanStack Query)
└── loadtest/                   # Skrip Grafana k6 untuk uji beban KRS & Webhook
```

---

## 2. Skema Basis Data (PostgreSQL 16)

Seluruh tabel operasional wajib memiliki kolom `tenant_id UUID NOT NULL` agar dapat diisolasi oleh kebijakan PostgreSQL Row-Level Security (RLS).

### A. Modul Tenant & Identity

```sql
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) UNIQUE NOT NULL,        -- misal: 'kampus-a', 'kampus-b'
    name VARCHAR(255) NOT NULL,
    public_key_ed25519 TEXT NOT NULL,        -- untuk verifikasi publik transkrip QR
    encrypted_private_key TEXT NOT NULL,     -- untuk penandatanganan PDF di worker
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    email VARCHAR(255) NOT NULL,
    password_hash TEXT NOT NULL,
    role VARCHAR(30) NOT NULL,               -- super_admin, admin_kampus, admin_prodi, dosen, mahasiswa
    program_study_id UUID,                   -- atribut ABAC untuk admin_prodi / dosen / mahasiswa
    advisor_id UUID REFERENCES users(id),    -- atribut ABAC: dosen wali mahasiswa
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (tenant_id, email)
);
```

### B. Modul Academic & Curriculum Versioning (DAG)

```sql
CREATE TABLE curriculum_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    program_study_id UUID NOT NULL,
    name VARCHAR(100) NOT NULL,              -- misal: 'Kurikulum 2026'
    is_active BOOLEAN DEFAULT TRUE
);

CREATE TABLE courses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    curriculum_version_id UUID NOT NULL REFERENCES curriculum_versions(id),
    code VARCHAR(30) NOT NULL,
    name VARCHAR(255) NOT NULL,
    credits INT NOT NULL CHECK (credits > 0),
    UNIQUE (tenant_id, curriculum_version_id, code)
);

-- Relasi Directed Acyclic Graph (DAG) untuk prasyarat mata kuliah
CREATE TABLE course_prerequisites (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    course_id UUID NOT NULL REFERENCES courses(id),
    prerequisite_course_id UUID NOT NULL REFERENCES courses(id),
    min_grade_point NUMERIC(3,2) DEFAULT 2.00,
    PRIMARY KEY (tenant_id, course_id, prerequisite_course_id),
    CHECK (course_id <> prerequisite_course_id)
);

-- Pemetaan mata kuliah lama ke baru jika kurikulum berubah
CREATE TABLE course_equivalencies (
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    old_course_id UUID NOT NULL REFERENCES courses(id),
    new_course_id UUID NOT NULL REFERENCES courses(id),
    PRIMARY KEY (tenant_id, old_course_id, new_course_id)
);
```

### C. Modul High-Concurrency KRS (`enrollment`)

```sql
CREATE TABLE class_sections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    term_id UUID NOT NULL,
    course_id UUID NOT NULL REFERENCES courses(id),
    lecturer_id UUID NOT NULL REFERENCES users(id),
    section_code VARCHAR(10) NOT NULL,       -- misal: 'IF-A'
    day_of_week SMALLINT NOT NULL,           -- 1 (Senin) s.d. 7 (Minggu)
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    quota INT NOT NULL CHECK (quota > 0),
    enrolled_count INT NOT NULL DEFAULT 0,
    CHECK (enrolled_count <= quota),         -- pengaman terakhir di level database
    CHECK (start_time < end_time)
);

CREATE TABLE enrollments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    student_id UUID NOT NULL REFERENCES users(id),
    class_section_id UUID NOT NULL REFERENCES class_sections(id),
    term_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING_APPROVAL', -- PENDING_APPROVAL, APPROVED, DROPPED
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (tenant_id, student_id, class_section_id)
);
```

### D. Modul Billing & Append-Only Ledger

```sql
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    student_id UUID NOT NULL REFERENCES users(id),
    term_id UUID NOT NULL,
    total_amount BIGINT NOT NULL CHECK (total_amount > 0),
    status VARCHAR(30) NOT NULL DEFAULT 'UNPAID', -- UNPAID, PAID, EXPIRED, LATE_PAYMENT_REVIEW
    provider_va_number VARCHAR(100),
    expires_at TIMESTAMPTZ NOT NULL,
    version INT NOT NULL DEFAULT 1,               -- optimistic locking untuk race condition expiry
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    invoice_id UUID NOT NULL REFERENCES invoices(id),
    student_id UUID NOT NULL REFERENCES users(id),
    entry_type VARCHAR(20) NOT NULL,              -- DEBIT, CREDIT, REVERSAL
    amount BIGINT NOT NULL CHECK (amount > 0),
    provider_tx_id VARCHAR(120),                  -- kunci idempotensi webhook
    description TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Mencegah saldo ganda saat webhook dikirim ulang berkali-kali
CREATE UNIQUE INDEX idx_ledger_idempotency
    ON ledger_entries (tenant_id, provider_tx_id)
    WHERE provider_tx_id IS NOT NULL;
```

### E. Modul Grading, Audit Log & Transcript

```sql
CREATE TABLE grades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    enrollment_id UUID UNIQUE NOT NULL REFERENCES enrollments(id),
    numeric_score NUMERIC(5,2),
    letter_grade VARCHAR(5),
    grade_point NUMERIC(3,2),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT',  -- DRAFT, SUBMITTED, APPROVED_PRODI, LOCKED_ACADEMIC
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    actor_id UUID NOT NULL REFERENCES users(id),
    entity_type VARCHAR(50) NOT NULL,             -- misal: 'grade', 'invoice'
    entity_id UUID NOT NULL,
    action VARCHAR(50) NOT NULL,
    before_state JSONB,
    after_state JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE transcript_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id),
    student_id UUID NOT NULL REFERENCES users(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING', -- PROCESSING, COMPLETED, FAILED
    payload_hash VARCHAR(64),
    signature_ed25519 TEXT,
    file_path TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
```

---

## 3. Mekanisme Isolasi Multi-Tenant (PostgreSQL RLS)

Setiap tabel operasional mengaktifkan RLS agar basis data menolak akses lintas kampus secara otomatis:

```sql
ALTER TABLE enrollments ENABLE ROW LEVEL SECURITY;
ALTER TABLE enrollments FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation_policy ON enrollments
    USING (tenant_id = current_setting('app.current_tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true)::uuid);
```

**Aturan Wajib di Kode Go (`internal/platform/db`):**

* Aplikasi **tidak boleh** menggunakan role `superuser` PostgreSQL (karena *superuser* melewati RLS), melainkan memakai role khusus aplikasi (misalnya `siakad_app_user`).
* Setiap eksekusi *service* dibungkus dalam *helper* `WithTenantTx(ctx, tenantID, func(tx pgx.Tx) error)`:
  1. Membuka transaksi (`pool.Begin(ctx)`).
  2. Menjalankan `SELECT set_config('app.current_tenant_id', $1, true)` (parameter `true` setara dengan `SET LOCAL` sehingga variabel otomatis terhapus begitu transaksi selesai/dikembalikan ke *connection pool*).
  3. Menjalankan fungsi bisnis dan melakukan `COMMIT` atau `ROLLBACK`.

---

## 4. Desain Konkurensi & Algoritma Inti

### A. Hybrid KRS Engine (Redis Lua + PostgreSQL `FOR UPDATE`)

Saat mahasiswa mengirim daftar `class_section_ids` dalam satu transaksi KRS:

1. **Validasi Pra-Kunci:** Cek status lunas UKT pada semester aktif, batas maksimum SKS, kelulusan prasyarat DAG, serta bentrok jadwal antar kelas yang dipilih.
2. **Deterministic Lock Ordering:** Urutkan array `class_section_ids` secara menaik (*ascending*) berdasarkan UUID untuk mencegah *deadlock* saat dua mahasiswa mengambil kombinasi kelas yang sama secara terbalik.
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
4. **PostgreSQL Commit:** Buka transaksi `WithTenantTx`, kunci baris kelas sesuai urutan UUID menggunakan `SELECT quota, enrolled_count FROM class_sections WHERE id = ANY($1) ORDER BY id ASC FOR UPDATE`, sisipkan baris ke `enrollments`, dan naikkan `enrolled_count`.
5. **Compensating Rollback:** Jika transaksi PostgreSQL gagal karena alasan apa pun, jalankan `INCR` di Redis untuk mengembalikan kuota sementara.

### B. Validator Prasyarat DAG (Algoritma Kahn)

Saat Admin Prodi menambahkan relasi prasyarat `A -> B`, sistem memuat graf prasyarat pada `curriculum_version_id` terkait di memori lalu menjalankan *Topological Sort* (Algoritma Kahn). Jika jumlah simpul yang berhasil diproses lebih kecil dari total simpul mata kuliah, berarti terdapat siklus (*circular dependency*) dan permintaan ditolak dengan `422 Unprocessable Entity`.

---

## 5. Kontrak API Utama (RESTful)

Seluruh *endpoint* di bawah `/api/v1` (kecuali `/auth/*`, `/verify/*`, dan `/webhooks/*`) mewajibkan header `Authorization: Bearer <access_token>`.

| Modul | Method & Endpoint | Fungsi Utama |
| :--- | :--- | :--- |
| **Auth & Demo** | `POST /api/v1/auth/login` | Login standar mengembalikan Access & Refresh Token. |
|  | `POST /api/v1/auth/demo-switch` | *One-Click Role Switcher* untuk berpindah peran & kampus demo. |
| **Academic** | `POST /api/v1/curriculums/:id/prerequisites` | Menambah prasyarat mata kuliah (memicu validasi siklus DAG). |
|  | `GET /api/v1/classes` | Daftar kelas terbuka beserta sisa kuota *real-time*. |
| **Enrollment** | `POST /api/v1/krs/submit` | Mengajukan paket KRS (Redis Lua + `FOR UPDATE` + *lock ordering*). |
|  | `PATCH /api/v1/krs/:id/approve` | Persetujuan KRS oleh Dosen Wali (validasi ABAC `advisor_id`). |
| **Billing** | `POST /api/v1/invoices` | Menerbitkan tagihan UKT baru + menulis baris `DEBIT` di buku besar. |
|  | `POST /api/v1/webhooks/payment` | Menerima notifikasi pembayaran (verifikasi HMAC-SHA256 & idempotensi). |
|  | `POST /api/v1/simulator/payment-actions` | Panel Simulator Lokal (trigger bayar, 5x duplikat, *expired*, *bad signature*). |
| **Grading** | `PATCH /api/v1/grades/:id/transition` | Transisi status nilai (`DRAFT` $\rightarrow$ `SUBMITTED` $\rightarrow$ `APPROVED_PRODI` $\rightarrow$ `LOCKED_ACADEMIC`) + tulis `audit_logs`. |
| **Transcript** | `POST /api/v1/transcripts/generate` | Mengantrekan tugas cetak PDF ke `Asynq` (mengembalikan `202 Accepted`). |
|  | `GET /api/v1/verify/:job_id` | *Endpoint* publik (tanpa login) untuk memverifikasi tanda tangan Ed25519 QR Code. |

---

## 6. Alur Verifikasi Kriptografi Transkrip PDF (Ed25519)

1. Mahasiswa memanggil `POST /api/v1/transcripts/generate` $\rightarrow$ API membuat baris di `transcript_jobs` (`PROCESSING`) dan mengirim *job* ke Redis `Asynq`.
2. *Worker* mengambil seluruh nilai berstatus `LOCKED_ACADEMIC`, menyusun *payload* JSON kanonis terurut (NIM, kode kampus, daftar mata kuliah + nilai, IPK), lalu menghitung *hash* `SHA-256`.
3. *Worker* menandatangani *hash* tersebut menggunakan *private key* **Ed25519** milik *tenant*.
4. *Worker* menghasilkan berkas PDF yang memuat QR Code berisi URL: `http://localhost:3000/verify/{job_id}?sig={signature_base64}`.
5. Saat pihak luar membuka URL tersebut, server mengambil `payload_hash` dari basis data dan `public_key_ed25519` milik kampus, lalu memverifikasi tanda tangan secara matematis. Jika satu huruf nilai saja diubah secara ilegal, verifikasi langsung gagal.