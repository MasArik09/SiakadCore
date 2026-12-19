# Task Breakdown & Execution Roadmap: SiakadCore

**Referensi:** [PRD (`docs/PRD.md`)](./PRD.md) (v1.1) & [System Design (`docs/DESIGN.md`)](./DESIGN.md)  
**Metode Eksekusi:** *Vertical Slice* (setiap fase menghasilkan fitur yang berjalan utuh dari *database* hingga antarmuka + pengujian).

---

## Fase 1: Fondasi, Infrastruktur Lokal & Isolasi Multi-Tenant

**Target:** Sistem berjalan lewat satu perintah Docker, isolasi data antar-kampus terbukti aman di level PostgreSQL RLS, dan pengguna bisa login serta berpindah peran demo.

### 1.1 Setup Repositori & Docker Compose

* [x] Buat struktur folder *Modular Monolith* (`backend/`, `frontend/`, `loadtest/`, `Makefile`).
* [x] Susun `docker-compose.yml` berisi layanan: PostgreSQL 16, Redis 7, Go API, Go Worker, dan Next.js Frontend.
* [x] Buat *script* inisialisasi PostgreSQL untuk membuat role aplikasi non-superuser (`siakad_app_user`) agar kebijakan RLS selalu berlaku.
* [x] Konfigurasi `Makefile` dengan perintah cepat: `make up`, `make migrate-up`, `make seed`, dan `make test`.

### 1.2 Fondasi Backend Go & Middleware RLS

* [x] Inisialisasi modul Go (`go mod init`), pasang Fiber, `pgx/v5`, `golang-migrate`, dan `redis/go-redis`.
* [x] Buat migrasi SQL pertama untuk tabel `tenants` dan `users`, lengkap dengan `ENABLE ROW LEVEL SECURITY` dan `FORCE ROW LEVEL SECURITY`.
* [x] Bangun *helper* `WithTenantTx(ctx, tenantID, fn)` di `internal/platform/db` yang selalu mengeksekusi `SELECT set_config('app.current_tenant_id', $1, true)` di dalam transaksi.
* [x] Tulis *integration test* khusus RLS: buktikan bahwa kueri `SELECT * FROM users` tanpa klausa `WHERE tenant_id` hanya mengembalikan data kampus aktif.

### 1.3 Autentikasi, Seeder & One-Click Role Switcher

* [x] Implementasikan `POST /api/v1/auth/login` (bcrypt/Argon2id + JWT Access & Refresh Token berisi klaim `tenant_id` dan `role`).
* [x] Implementasikan `POST /api/v1/auth/demo-switch` untuk berpindah akun demo secara instan.
* [x] Buat *seeder* awal: 2 kampus (`Kampus A` & `Kampus B`) beserta akun Admin Kampus, Admin Prodi, Dosen Wali, dan Mahasiswa di masing-masing kampus.
* [x] Inisialisasi Next.js (Tailwind + TanStack Query), buat halaman Login dengan tombol **One-Click Role Switcher** dan *layout* dasbor dasar yang menampilkan identitas kampus aktif.

**Definition of Done (DoD) Fase 1:** `docker compose up` berjalan tanpa error, *integration test* RLS lulus 100%, dan di *browser* kamu bisa berpindah antara Admin Kampus A dan Kampus B dengan data yang terisolasi penuh.

---

## Fase 2: Inti Akademik, Mesin KRS High-Concurrency & Hardening

**Target:** Modul tersulit selesai lebih awal—validasi prasyarat DAG bekerja, pengujian beban k6 membuktikan nol *overbooking* saat ratusan mahasiswa berebut kursi kelas, dan seluruh celah arsitektur pra-Fase 3 tertutup.

### 2.1 Kurikulum Versioning & Validator Prasyarat DAG

* [x] Buat migrasi SQL untuk tabel `curriculum_versions`, `courses`, `course_prerequisites`, `course_equivalencies`, `class_sections`, dan `enrollments` (beserta kebijakan RLS dan `CHECK (enrolled_count <= quota)`).
* [x] Implementasikan modul `academic`: CRUD kurikulum, mata kuliah, dan kelas.
* [x] Implementasikan algoritma *Topological Sort* (Algoritma Kahn) pada `POST /api/v1/curriculums/:id/prerequisites` untuk menolak *circular dependency* (`422 Unprocessable Entity`).
* [x] Tulis *unit test* untuk menguji graf prasyarat valid maupun yang memiliki siklus (A -> B -> C -> A).

### 2.2 Mesin KRS High-Concurrency (Hybrid Redis + PostgreSQL)

* [x] Buat *seeder* sinkronisasi kuota kelas awal dari PostgreSQL ke Redis (`krs:quota:{tenant_id}:{class_section_id}`).
* [x] Implementasikan validasi pra-kunci di modul `enrollment`: cek batas SKS, kelulusan prasyarat DAG, dan deteksi bentrok jadwal (`start_a < end_b AND start_b < end_a`).
* [x] Implementasikan *deterministic lock ordering* (mengurutkan `class_section_ids` secara menaik).
* [x] Implementasikan Redis Lua Script atomik sebagai gerbang kuota + *compensating rollback* (`INCR`) jika transaksi PostgreSQL gagal.
* [x] Implementasikan transaksi PostgreSQL `SELECT ... FOR UPDATE` pada `POST /api/v1/krs/submit`.
* [x] Implementasikan `PATCH /api/v1/krs/:id/approve` dengan validasi ABAC (`advisor_id == dosen.id`).

### 2.3 Antarmuka KRS & Uji Beban k6 Pertama

* [x] Bangun halaman pengisian KRS untuk Mahasiswa dan halaman persetujuan KRS untuk Dosen Wali di Next.js.
* [x] Buat skrip *seeding* 500 akun mahasiswa dan 1 kelas berkuota 40 kursi.
* [x] Tulis skrip `loadtest/krs_race.js` menggunakan Grafana k6: 500 *virtual users* memanggil `POST /api/v1/krs/submit` pada detik yang sama.
* [x] Jalankan uji beban dan verifikasi di PostgreSQL bahwa tepat 40 baris tersimpan di `enrollments` dan `enrolled_count = 40` tanpa satu pun *deadlock* atau *overbooking*.

### 2.4 Architecture Hardening & Pra-Fase 3 Gap Closure

* [x] Rapikan dokumentasi ke `docs/` (`PRD.md`, `DESIGN.md`, `ROADMAP.md`), tambah `README.md` root awal, dan `.env.example`.
* [x] Buat migrasi `000003`: tabel `academic_terms` (ber-RLS, 1 semester aktif per tenant), kolom `nim`, `curriculum_version_id`, `last_ips` pada `users`, dan ganti `UNIQUE` penuh pada `enrollments` menjadi *partial unique index* (`WHERE status <> 'DROPPED'`) agar kelas yang di-drop dapat diambil ulang.
* [x] Tambahkan `program_study_id` ke klaim JWT, tegakkan ABAC `admin_prodi` pada mutasi kurikulum/MK/prasyarat/kelas, dan tulis unit test middleware `RequireAuth` (`X-Tenant-Code` mismatch -> `403`).
* [x] Implementasikan batas SKS dinamis berbasis `last_ips` (`MaxCreditsForIPS`), *self-healing* kuota Redis saat `DROPPED`, endpoint `GET /api/v1/terms`, serta helper `DecryptTenantPrivateKey` / `SignCanonicalPayload` / `VerifyCanonicalHash` Ed25519 + unit test.
* [x] Pasang *shared Docker volume* `transcripts_data` antara container `api` dan `worker` di `docker-compose.yml`.

**Definition of Done (DoD) Fase 2:** Skrip k6 membuktikan 0 *overbooking* dan 0 *deadlock* pada perebutan 40 kursi oleh 500 pengguna, validator DAG menolak prasyarat melingkar, retake kelas `DROPPED` berhasil, dan ABAC `admin_prodi` + isolasi RLS seluruh tabel lulus uji otomatis.

---

## Fase 3: Buku Besar UKT & Simulator Payment Gateway Lokal

**Target:** Pencatatan keuangan memakai *database-enforced immutable append-only ledger*, *webhook* pembayaran tahan duplikasi & *race condition*, dan status lunas UKT terhubung langsung ke syarat pengisian KRS tanpa merusak uji beban k6.

### 3.1 Append-Only Ledger & PaymentProvider Adapter

* [x] Buat migrasi SQL (`000004`) untuk tabel `invoices` (dengan kolom `version` dan `UNIQUE (tenant_id, student_id, term_id)`) dan `ledger_entries` (dengan *partial unique index* pada `(tenant_id, provider_tx_id)`).
* [x] Tegakkan *database-level immutability* pada `ledger_entries`: `REVOKE UPDATE, DELETE, TRUNCATE` + `GRANT SELECT, INSERT` saja ke `siakad_app_user` + trigger `prevent_append_only_mutation()`.
* [x] Definisikan antarmuka `PaymentProvider` (`CreateInvoice`, `VerifyWebhook`) di modul `billing` dengan payload *webhook* bertanda tangan HMAC-SHA256 yang memuat `tenant_id` (RLS-safe tanpa JWT).
* [x] Implementasikan *adapter* `MockPaymentProvider` (menghasilkan nomor VA tiruan dan menandatangani *payload* dengan HMAC-SHA256).
* [x] Implementasikan `POST /api/v1/invoices` & `GET /api/v1/invoices/my` untuk menerbitkan tagihan UKT sekaligus menulis baris `DEBIT` di `ledger_entries` dan menghitung saldo via agregasi buku besar.

### 3.2 Idempotensi Webhook, CAS Retry Loop & Integrasi KRS

* [x] Implementasikan `POST /api/v1/webhooks/payment`: verifikasi tanda tangan HMAC-SHA256, resolusi `tenant_id` ke `WithTenantTx`, cek idempotensi via `provider_tx_id`, dan catat baris `CREDIT` di `ledger_entries`.
* [x] Implementasikan *cron job* di `Asynq` Worker (iterasi `list_active_tenants()` -> `WithTenantTx` per tenant) untuk mengubah tagihan `UNPAID` melewati `expires_at` menjadi `EXPIRED`.
* [x] Implementasikan *Optimistic CAS Retry Loop* (`version`) untuk menangani *race condition* (Expiry vs Payment): jika *webhook* sah masuk saat atau tepat setelah tagihan menjadi `EXPIRED`, arahkan status ke `LATE_PAYMENT_REVIEW` sambil tetap mencatat `CREDIT`.
* [x] Hubungkan validasi status lunas UKT (`PAID` pada `term_id` target) dari modul `billing` ke validasi pra-kunci di modul `enrollment` (`SubmitKRS`).
* [x] Perbarui `cmd/seed` (tagihan UKT semester aktif Mahasiswa demo diawali **`UNPAID`**) dan `cmd/seed-loadtest` (500 akun sintetis otomatis di-seed invoice **`PAID`** + `DEBIT`/`CREDIT` agar `krs_race.js` tetap lulus 40/460).

### 3.3 Panel Simulator Payment Gateway, Frontend & k6 Webhook Loadtest

* [x] Implementasikan `POST /api/v1/simulator/payment-actions` untuk memicu 5 skenario uji: Bayar Sukses, Kirim 5 Webhook Duplikat Serentak, Simulasi Bayar Setelah Expired, Kirim Signature Palsu, dan Reset/Terbitkan Tagihan `UNPAID` untuk demo ulang.
* [x] Bangun antarmuka halaman Tagihan UKT Mahasiswa (`/billing`) dan **Panel Simulator Payment Gateway** di Next.js.
* [x] Tulis skrip `loadtest/webhook_idempotency.js` + target `make loadtest-webhook` (100 VU mengirim *webhook* duplikat serentak + 20 VU *signature* palsu) dan verifikasi tepat 1 baris `CREDIT`, 0 *double-credit*, dan 20 `401`.
* [x] Jalankan ulang `make loadtest` (`krs_race.js`) untuk memastikan tidak ada regresi setelah integrasi syarat UKT lunas.

**Definition of Done (DoD) Fase 3:** 100 *webhook* duplikat serentak (k6) dan 5x duplikat (UI) hanya menghasilkan tepat 1 baris `CREDIT`, `UPDATE`/`DELETE` pada `ledger_entries` ditolak PostgreSQL, tanda tangan palsu ditolak (`401`), mahasiswa demo (`UNPAID`) ditolak saat submit KRS lalu lolos setelah bayar via Simulator, dan `krs_race.js` tetap lulus 40/460.

---

## Fase 4: Alur Nilai, Transkrip QR Ed25519 & Finalisasi Portofolio

**Target:** Siklus akademik tuntas hingga cetak transkrip terverifikasi kriptografi ganda, lengkap dengan dokumentasi teknis dan video demo untuk CV/GitHub.

### 4.1 State Machine Nilai & Immutable Audit Log

* [x] Buat migrasi SQL (`000006`, lanjutan pasca `000005_add_invoice_provider_fields`) untuk tabel `grades`, `audit_logs` (`GRANT SELECT, INSERT` + trigger immutability), dan `transcript_jobs` (memuat `canonical_payload JSONB`, `payload_hash`, `signature_ed25519`, `file_path`).
* [x] Implementasikan `PATCH /api/v1/grades/:id/transition` dengan aturan transisi ketat (`DRAFT` -> `SUBMITTED` -> `APPROVED_PRODI` -> `LOCKED_ACADEMIC`) plus alur pasca-kunci `GRADE_REVISION_REQUEST` (`LOCKED_ACADEMIC` -> `GRADE_REVISION_REQUEST` -> `LOCKED_ACADEMIC`).
* [x] Sinkronkan nilai lulus yang mencapai `LOCKED_ACADEMIC` secara otomatis ke tabel `student_completed_courses` (agar langsung membuka mata kuliah lanjutan di validator DAG KRS).
* [x] Pastikan setiap transisi otomatis menulis rekaman `before_state` dan `after_state` (JSONB) ke `audit_logs`.
* [x] Bangun antarmuka input nilai (Dosen — ABAC pengampu kelas), persetujuan/penguncian/revisi nilai (Admin Prodi/Kampus), dan tampilan riwayat *audit log*.

### 4.2 Background Worker Transkrip PDF & Dual Public Verification

* [x] Verifikasi kunci **Ed25519** milik setiap *tenant* didekripsi via `crypto.DecryptTenantPrivateKey`.
* [x] Implementasikan `POST /api/v1/transcripts/generate` (`202 Accepted`), `GET /api/v1/transcripts` (polling status), dan `GET /api/v1/transcripts/:job_id/download` (streaming PDF dari shared volume `transcripts_data` dengan ABAC kepemilikan).
* [x] Implementasikan *handler* di `cmd/worker`: ambil nilai `LOCKED_ACADEMIC`, bangun `canonical_payload` terurut (NIM, kampus, daftar MK+nilai, IPK), hitung SHA-256, tanda tangani dengan Ed25519, cetak PDF berisi QR Code ke `transcripts_data`, dan simpan snapshot ke `transcript_jobs`.
* [x] Implementasikan fungsi `SECURITY DEFINER` `get_public_transcript_verification(UUID)`, endpoint publik `GET /api/v1/verify/:job_id` (*dual verification*: validasi Ed25519 atas snapshot + *live tamper check* terhadap `grades`), dan halaman Next.js `/verify`.

### 4.3 Dokumentasi Portofolio (Local-First)

* [x] Susun `docs/BENCHMARK.md` berisi skenario k6 (`krs_race.js` & `webhook_idempotency.js`), hasil latensi (*p95/p99*), dan bukti kueri basis data bahwa kuota KRS & buku besar UKT akurat.
* [x] Finalisasi `README.md` root: diagram arsitektur final, *Architecture Decision Record* (ADR), panduan lengkap `docker compose up`, dan sorotan bukti uji.
* [ ] Rekam video demo singkat (2–4 menit) secara manual menggunakan panduan alur demo di `README.md` yang memperlihatkan: *One-Click Role Switcher* (isolasi kampus), Panel Simulator Pembayaran (UKT `UNPAID` -> KRS ditolak -> bayar -> KRS lolos + duplikasi *webhook*), uji beban KRS k6, dan verifikasi QR Code transkrip PDF + simulasi deteksi *tampering*.

**Definition of Done (DoD) Fase 4:** Transkrip PDF berhasil dicetak asinkron dan diunduh dari browser, QR Code-nya tervalidasi asli di `/verify` (dan langsung mendeteksi `TAMPERED` jika 1 nilai di tabel `grades` atau tanda tangan dimanipulasi), serta repositori GitHub siap dicantumkan di CV.
