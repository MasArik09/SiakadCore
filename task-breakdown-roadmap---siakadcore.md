# Task Breakdown & Execution Roadmap: SiakadCore

**Referensi:** `PRD.md` (v1.0) & `DESIGN.md`\
**Metode Eksekusi:** *Vertical Slice* (setiap fase menghasilkan fitur yang berjalan utuh dari *database* hingga antarmuka + pengujian).

---

## Fase 1: Fondasi, Infrastruktur Lokal & Isolasi Multi-Tenant

**Target:** Sistem berjalan lewat satu perintah Docker, isolasi data antar-kampus terbukti aman di level PostgreSQL RLS, dan pengguna bisa login serta berpindah peran demo.

### 1.1 Setup Repositori & Docker Compose

* \[x\] Buat struktur folder *Modular Monolith* (`backend/`, `frontend/`, `loadtest/`, `Makefile`).
* \[x\] Susun `docker-compose.yml` berisi layanan: PostgreSQL 16, Redis 7, Go API, Go Worker, dan Next.js Frontend.
* \[x\] Buat *script* inisialisasi PostgreSQL untuk membuat role aplikasi non-superuser (`siakad_app_user`) agar kebijakan RLS selalu berlaku.
* \[x\] Konfigurasi `Makefile` dengan perintah cepat: `make up`, `make migrate-up`, `make seed`, dan `make test`.

### 1.2 Fondasi Backend Go & Middleware RLS

* \[x\] Inisialisasi modul Go (`go mod init`), pasang Fiber, `pgx/v5`, `golang-migrate`, dan `redis/go-redis`.
* \[x\] Buat migrasi SQL pertama untuk tabel `tenants` dan `users`, lengkap dengan `ENABLE ROW LEVEL SECURITY` dan `FORCE ROW LEVEL SECURITY`.
* \[x\] Bangun *helper* `WithTenantTx(ctx, tenantID, fn)` di `internal/platform/db` yang selalu mengeksekusi `SELECT set_config('app.current_tenant_id', $1, true)` di dalam transaksi.
* \[x\] Tulis *integration test* khusus RLS: buktikan bahwa kueri `SELECT * FROM users` tanpa klausa `WHERE tenant_id` hanya mengembalikan data kampus aktif.

### 1.3 Autentikasi, Seeder & One-Click Role Switcher

* \[x\] Implementasikan `POST /api/v1/auth/login` (bcrypt/Argon2id + JWT Access & Refresh Token berisi klaim `tenant_id` dan `role`).
* \[x\] Implementasikan `POST /api/v1/auth/demo-switch` untuk berpindah akun demo secara instan.
* \[x\] Buat *seeder* awal: 2 kampus (`Kampus A` & `Kampus B`) beserta akun Admin Kampus, Admin Prodi, Dosen Wali, dan Mahasiswa di masing-masing kampus.
* \[x\] Inisialisasi Next.js (Tailwind + TanStack Query), buat halaman Login dengan tombol **One-Click Role Switcher** dan *layout* dasbor dasar yang menampilkan identitas kampus aktif.

**Definition of Done (DoD) Fase 1:** `docker compose up` berjalan tanpa error, *integration test* RLS lulus 100%, dan di *browser* kamu bisa berpindah antara Admin Kampus A dan Kampus B dengan data yang terisolasi penuh.

---

## Fase 2: Inti Akademik & Mesin KRS High-Concurrency

**Target:** Modul tersulit selesai lebih awal—validasi prasyarat DAG bekerja, dan pengujian beban k6 membuktikan nol *overbooking* saat ratusan mahasiswa berebut kursi kelas.

### 2.1 Kurikulum Versioning & Validator Prasyarat DAG

* \[ \] Buat migrasi SQL untuk tabel `curriculum_versions`, `courses`, `course_prerequisites`, `course_equivalencies`, `class_sections`, dan `enrollments` (beserta kebijakan RLS dan `CHECK (enrolled_count <= quota)`).
* \[ \] Implementasikan modul `academic`: CRUD kurikulum, mata kuliah, dan kelas.
* \[ \] Implementasikan algoritma *Topological Sort* (Algoritma Kahn) pada `POST /api/v1/curriculums/:id/prerequisites` untuk menolak *circular dependency* (`422 Unprocessable Entity`).
* \[ \] Tulis *unit test* untuk menguji graf prasyarat valid maupun yang memiliki siklus (A $\rightarrow$ B $\rightarrow$ C $\rightarrow$ A).

### 2.2 Mesin KRS High-Concurrency (Hybrid Redis + PostgreSQL)

* \[ \] Buat *seeder* sinkronisasi kuota kelas awal dari PostgreSQL ke Redis (`krs:quota:{tenant_id}:{class_section_id}`).
* \[ \] Implementasikan validasi pra-kunci di modul `enrollment`: cek batas SKS, kelulusan prasyarat DAG, dan deteksi bentrok jadwal (`start_a < end_b AND start_b < end_a`).
* \[ \] Implementasikan *deterministic lock ordering* (mengurutkan `class_section_ids` secara menaik).
* \[ \] Implementasikan Redis Lua Script atomik sebagai gerbang kuota + *compensating rollback* (`INCR`) jika transaksi PostgreSQL gagal.
* \[ \] Implementasikan transaksi PostgreSQL `SELECT ... FOR UPDATE` pada `POST /api/v1/krs/submit`.
* \[ \] Implementasikan `PATCH /api/v1/krs/:id/approve` dengan validasi ABAC (`advisor_id == dosen.id`).

### 2.3 Antarmuka KRS & Uji Beban k6 Pertama

* \[ \] Bangun halaman pengisian KRS untuk Mahasiswa dan halaman persetujuan KRS untuk Dosen Wali di Next.js.
* \[ \] Buat skrip *seeding* 500 akun mahasiswa dan 1 kelas berkuota 40 kursi.
* \[ \] Tulis skrip `loadtest/krs_race.js` menggunakan Grafana k6: 500 *virtual users* memanggil `POST /api/v1/krs/submit` pada detik yang sama.
* \[ \] Jalankan uji beban dan verifikasi di PostgreSQL bahwa tepat 40 baris tersimpan di `enrollments` dan `enrolled_count = 40` tanpa satu pun *deadlock* atau *overbooking*.

**Definition of Done (DoD) Fase 2:** Skrip k6 membuktikan 0 *overbooking* dan 0 *deadlock* pada perebutan 40 kursi oleh 500 pengguna, serta validator DAG berhasil menolak prasyarat melingkar.

---

## Fase 3: Buku Besar UKT & Simulator Payment Gateway Lokal

**Target:** Pencatatan keuangan memakai *append-only ledger*, *webhook* pembayaran tahan duplikasi, dan status lunas UKT terhubung langsung ke syarat pengisian KRS.

### 3.1 Append-Only Ledger & PaymentProvider Adapter

* \[ \] Buat migrasi SQL untuk tabel `invoices` (dengan kolom `version`) dan `ledger_entries` (dengan *partial unique index* pada `(tenant_id, provider_tx_id)`).
* \[ \] Definisikan antarmuka `PaymentProvider` (`CreateInvoice`, `VerifyWebhook`) di modul `billing`.
* \[ \] Implementasikan *adapter* `MockPaymentProvider` (menghasilkan nomor VA tiruan dan menandatangani *payload* dengan HMAC-SHA256).
* \[ \] Implementasikan `POST /api/v1/invoices` untuk menerbitkan tagihan UKT sekaligus menulis baris `DEBIT` di `ledger_entries`.

### 3.2 Idempotensi Webhook & Race Condition Handling

* \[ \] Implementasikan `POST /api/v1/webhooks/payment`: verifikasi tanda tangan HMAC-SHA256, cek idempotensi via `provider_tx_id`, dan catat baris `CREDIT` di `ledger_entries`.
* \[ \] Implementasikan *cron job* di `Asynq` Worker untuk mengubah tagihan melewati `expires_at` menjadi `EXPIRED`.
* \[ \] Tangani *race condition* (Expiry vs Payment): jika *webhook* sah masuk saat tagihan sudah `EXPIRED`, gunakan *optimistic locking* (`version`) dan arahkan status ke `LATE_PAYMENT_REVIEW`.
* \[ \] Hubungkan validasi status lunas UKT dari modul `billing` ke validasi pra-kunci di modul `enrollment` (KRS).

### 3.3 Panel Simulator Payment Gateway (Frontend & Testing)

* \[ \] Implementasikan `POST /api/v1/simulator/payment-actions` untuk memicu 4 skenario uji: Bayar Sukses, Kirim 5 Webhook Duplikat Serentak, Simulasi Bayar Setelah Expired, dan Kirim Signature Palsu.
* \[ \] Bangun antarmuka halaman Tagihan UKT Mahasiswa dan **Panel Simulator Payment Gateway** di Next.js.
* \[ \] Uji seluruh 4 skenario dari UI dan pastikan saldo di `ledger_entries` tetap konsisten.

**Definition of Done (DoD) Fase 3:** Mengirim 5 *webhook* duplikat serentak hanya menghasilkan 1 baris `CREDIT`, tanda tangan palsu ditolak (`401`), dan mahasiswa yang belum lunas UKT otomatis ditolak saat mencoba submit KRS.

---

## Fase 4: Alur Nilai, Transkrip QR Ed25519 & Finalisasi Portofolio

**Target:** Siklus akademik tuntas hingga cetak transkrip terverifikasi kriptografi, lengkap dengan dokumentasi teknis dan video demo untuk CV/GitHub.

### 4.1 State Machine Nilai & Audit Log

* \[ \] Buat migrasi SQL untuk tabel `grades`, `audit_logs`, dan `transcript_jobs`.
* \[ \] Implementasikan `PATCH /api/v1/grades/:id/transition` dengan aturan transisi ketat (`DRAFT` $\rightarrow$ `SUBMITTED` $\rightarrow$ `APPROVED_PRODI` $\rightarrow$ `LOCKED_ACADEMIC`).
* \[ \] Pastikan setiap transisi otomatis menulis rekaman `before_state` dan `after_state` (JSONB) ke `audit_logs`.
* \[ \] Bangun antarmuka input nilai (Dosen), persetujuan nilai (Admin Prodi/Kampus), dan tampilan riwayat *audit log*.

### 4.2 Background Worker Transkrip PDF & Verifikasi Publik

* \[ \] Pastikan setiap *tenant* memiliki pasangan kunci **Ed25519** (public & encrypted private key) saat *seeding*.
* \[ \] Implementasikan `POST /api/v1/transcripts/generate` yang memasukkan tugas ke Redis `Asynq` dan langsung mengembalikan `202 Accepted`.
* \[ \] Implementasikan *handler* di `cmd/worker`: ambil nilai berstatus `LOCKED_ACADEMIC`, hitung *hash* SHA-256, tanda tangani dengan Ed25519, lalu cetak berkas PDF berisi QR Code.
* \[ \] Implementasikan `GET /api/v1/verify/:job_id` (publik tanpa login) dan halaman Next.js `/verify` untuk memvalidasi keaslian tanda tangan digital transkrip.

### 4.3 Dokumentasi Portofolio (Local-First)

* \[ \] Susun `BENCHMARK.md` berisi skenario k6, tangkapan layar hasil latensi (*p95/p99*), dan bukti kueri basis data bahwa kuota KRS akurat.
* \[ \] Tulis `README.md` komprehensif: diagram arsitektur, *Architecture Decision Record* (ADR), serta panduan menjalankan seluruh sistem lewat `docker compose up`.
* \[ \] Rekam video demo singkat (2–4 menit) yang memperlihatkan: *One-Click Role Switcher* (isolasi kampus), Panel Simulator Pembayaran (duplikasi *webhook*), uji beban KRS k6, dan verifikasi QR Code transkrip PDF.

**Definition of Done (DoD) Fase 4:** Transkrip PDF berhasil dicetak secara asinkron, QR Code-nya tervalidasi asli di `/verify` (dan gagal jika data dimanipulasi), serta repositori GitHub siap dicantumkan di CV.