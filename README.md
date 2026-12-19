# SiakadCore

**Multi-Tenant Academic ERP & High-Concurrency Enrollment Engine** — proyek portofolio *Software Engineering* skala produksi bergaya **Modular Monolith** (**Go Fiber + Asynq + PostgreSQL 16 `FORCE RLS` + Redis 7 + Next.js 15**), dirancang 100% *local-first* via Docker Compose dengan biaya operasional Rp0.

---

## 4 Pilar Rekayasa Utama

1. **Database-Level Multi-Tenant Isolation (PostgreSQL `FORCE ROW LEVEL SECURITY`)**  
   Layanan `api` dan `worker` terhubung memakai role non-superuser (`siakad_app_user` dengan `NOBYPASSRLS`) yang diverifikasi saat *startup* (`db.VerifyNonSuperuser`). Setiap transaksi menjalankan `SELECT set_config('app.current_tenant_id', $1, true)` (`SET LOCAL`) di dalam `db.WithTenantTx`, sehingga kueri tanpa `WHERE tenant_id` tetap terisolasi penuh di tingkat mesin basis data.
2. **High-Concurrency KRS Engine (Redis Lua + PostgreSQL `FOR UPDATE`)**  
   Menggabungkan validator prasyarat graf asiklik (**DAG — Algoritma Kahn**), batas SKS dinamis berbasis IPS, deteksi bentrok jadwal, syarat lunas UKT, *deterministic lock ordering*, gerbang kuota atomik **Redis Lua Script**, penguncian baris `SELECT ... FOR UPDATE`, *compensating rollback*, serta *self-healing quota sync*.
3. **Database-Enforced Immutable Billing Ledger & Payment Simulator**  
   Buku besar UKT *append-only* (`ledger_entries`) yang ditegakkan lewat `REVOKE UPDATE, DELETE, TRUNCATE` + trigger PostgreSQL `prevent_append_only_mutation()`. Dilengkapi `PaymentProvider` *adapter pattern* (`MockPaymentProvider` bawaan + `PayMockProvider` opsional), verifikasi HMAC-SHA256, idempotensi *webhook* via *partial unique index*, dan *Optimistic CAS Retry Loop* untuk *race condition* `EXPIRED` vs `PAID`.
4. **Verifiable Academic Workflow & Cryptographic Transcripts (Ed25519)**  
   *State machine* penilaian ketat (`DRAFT` -> `SUBMITTED` -> `APPROVED_PRODI` -> `LOCKED_ACADEMIC` <-> `GRADE_REVISION_REQUEST`) dengan ABAC pengampu/prodi, sinkronisasi otomatis ke `student_completed_courses` (membuka prasyarat DAG KRS), *immutable audit log* JSONB, cetak PDF ber-QR Code secara asinkron lewat `Asynq` ke *shared Docker volume*, dan portal publik `/verify` (**Dual Verification**: validasi Ed25519 + *live database tamper detection*).

---

## Arsitektur Sistem

```mermaid
flowchart LR
    Web["Next.js 15 Frontend (:3000)"] -->|REST + JWT + X-Tenant-Code| API["Go Fiber API (:8080/8081)"]
    Pub["Public Verifier / QR Scan"] -->|GET /api/v1/verify/:job_id| API
    K6["Grafana k6 Loadtest"] -->|500 VU KRS / 120 VU Webhook| API
    API -->|Lua Atomic Quota + Asynq Enqueue| Redis[("Redis 7")]
    API -->|WithTenantTx + FORCE RLS| PG[("PostgreSQL 16 (siakad_app_user)")]
    Redis -->|Async PDF Jobs & Expiry Cron| Worker["Go Asynq Worker"]
    Worker -->|WithTenantTx + FORCE RLS| PG
    Worker -->|Write Signed Ed25519 PDF| Vol[("Shared Volume: transcripts_data")]
    Vol -->|ABAC Stream Download| API
```

---

## Architecture Decision Records (ADR)

| ID | Keputusan Arsitektur | Alasan & Trade-offs |
| :--- | :--- | :--- |
| **ADR-001** | **Modular Monolith (`internal/modules/*`)** | Menjaga batas domain tegas (`tenant`, `identity`, `academic`, `enrollment`, `billing`, `grading`) via *interface* kontrak sempit sambil tetap mempertahankan transaksi ACID tunggal lintas modul tanpa overhead *distributed saga*. |
| **ADR-002** | **PostgreSQL `FORCE RLS` + Non-Superuser Role + `SET LOCAL`** | Menghilangkan kelas bug *forgot `WHERE tenant_id`* di level aplikasi. `SET LOCAL` memastikan *connection pooling* tidak pernah membocorkan konteks tenant antar-request. Jalur publik tanpa JWT (webhook, cron, `/verify`) memakai verifikasi kriptografis atau fungsi `SECURITY DEFINER` sempit. |
| **ADR-003** | **Hybrid Redis Lua Gatekeeper + PostgreSQL `SELECT ... FOR UPDATE`** | Menolak 92% lonjakan trafik saat kuota habis di memori Redis dalam hitungan milidetik (`409 Conflict`) sehingga PostgreSQL tidak terbebani *lock contention*, sementara `FOR UPDATE` + `CHECK (enrolled_count <= quota)` tetap menjadi sumber kebenaran absolut. |
| **ADR-004** | **Defense-in-Depth Immutability (`ledger_entries` & `audit_logs`)** | Pencatatan keuangan dan riwayat perubahan nilai dilindungi dua lapis: `REVOKE UPDATE, DELETE, TRUNCATE` pada role aplikasi (`SQLSTATE 42501`) dan trigger `prevent_append_only_mutation()` yang bahkan menolak mutasi oleh superuser (`SQLSTATE 55000`). |
| **ADR-005** | **Ed25519 Per-Tenant Keys (AES-256-GCM) + Dual Public Verification** | Setiap kampus memiliki pasangan kunci Ed25519 terpisah. Verifikasi publik `/verify/:job_id` tidak hanya mengecek tanda tangan snapshot PDF, tetapi juga menghitung ulang SHA-256 kanonis dari tabel `grades` aktif agar manipulasi nilai pasca-cetak langsung terdeteksi (`TAMPERED_OR_OUTDATED`). |

---

## Sorotan Bukti Uji & Benchmark

Seluruh bukti detail, kueri SQL, dan metrik persentil terdokumentasi lengkap di [`docs/BENCHMARK.md`](./docs/BENCHMARK.md).

| Pengujian | Skenario | Hasil Empiris Aktual |
| :--- | :--- | :--- |
| **k6 KRS Concurrency** (`krs_race.js`) | 500 VU berebut 1 kelas berkuota 40 kursi secara serentak | Tepat **`40` HTTP `201`**, **`460` HTTP `409`**, **`0` `5xx`** (`p95 = 204.05ms`, `1,584 req/s`). PostgreSQL `enrolled_count = 40`, Redis quota = `0`. **0 overbooking, 0 deadlock.** |
| **k6 Webhook Idempotency** (`webhook_idempotency.js`) | 100 VU *webhook* duplikat serentak + 20 VU *signature* palsu | Tepat **`100` HTTP `200`** (`1` diproses + `99` idempoten), **`20` HTTP `401`**, **`0` `5xx`** (`p95 = 34.88ms`). PostgreSQL `ledger_entries`: tepat **`1` baris `CREDIT`**, saldo `0`. |
| **RLS & Immutability Suite** (`go test ./...`) | Isolasi 2 tenant pada `MaxConns=1`, `REVOKE` & trigger immutability | **100% PASS** pada seluruh 8 paket Go (termasuk `users`, `academic_terms`, `invoices`, `ledger_entries`, `audit_logs`, `transcript_jobs`, `get_public_transcript_verification`). |
| **End-to-End Grading & Ed25519 Verify** | `DRAFT -> SUBMITTED -> APPROVED_PRODI -> LOCKED_ACADEMIC` -> PDF Worker -> `/verify` | PDF QR `4.6 KB` (`%PDF-`) selesai `<500ms`; `/verify` publik mengembalikan `VALID`, menolak signature palsu (`INVALID_SIGNATURE`), dan langsung menandai `TAMPERED_OR_OUTDATED` ketika nilai terkunci berubah. |

---

## Quickstart Lokal (1 Perintah Docker Compose)

### Prasyarat
* Docker Desktop / Docker Engine + Docker Compose v2
* (Opsional) Go 1.26+ untuk menjalankan `make test` secara langsung dari host

### Langkah Menjalankan

1. Salin konfigurasi lingkungan contoh (ubah port pada `.env` bila `5432`, `6379`, atau `8080` sudah digunakan layanan lain di mesin Anda):
   ```bash
   cp .env.example .env
   ```
2. Bangun dan jalankan seluruh layanan (PostgreSQL 16, Redis 7, `bootstrap` migrasi & seeder otomatis, Go API, Go Asynq Worker, dan Next.js 15):
   ```bash
   docker compose up -d --build
   ```
3. Buka portal web di **`http://localhost:3000`** dan gunakan tombol **One-Click Role Switcher** (kata sandi default seluruh akun demo: `Password123!`).

### Akun Demo Bawaan (Kampus A & Kampus B)

| Kampus (`X-Tenant-Code`) | Peran | Email | Fokus Demo |
| :--- | :--- | :--- | :--- |
| **Universitas Nusantara (`kampus-a`)** | Admin Kampus | `admin@kampus-a.ac.id` | Dasbor RLS, Kunci Nilai (`LOCKED_ACADEMIC`), Resolusi Revisi, Immutable Audit Log |
| | Admin Prodi IF | `prodi.if@kampus-a.ac.id` | Kurikulum & Prasyarat DAG (uji penolakan siklus `422`), Approval Nilai Prodi |
| | Dosen Wali | `dosen.wali@kampus-a.ac.id` | Persetujuan/Drop KRS bimbingan (ABAC), Input Nilai kelas ampu |
| | Mahasiswa | `mahasiswa@kampus-a.ac.id` | Tagihan UKT (`UNPAID` awal) & Payment Simulator, Pengisian KRS, Cetak Transkrip PDF QR |
| **Institut Teknologi Merdeka (`kampus-b`)** | 4 Peran Lengkap | `*@kampus-b.ac.id` | Pembuktian isolasi penuh antar-kampus (PostgreSQL `FORCE RLS`) |

### Menjalankan Pengujian & Benchmark

```bash
# Unit test + Integration test RLS & Immutability terhadap PostgreSQL aktif
make test

# Uji beban 500 VU perebutan 40 kursi KRS (Grafana k6)
make loadtest

# Uji beban 100 VU webhook duplikat serentak + 20 VU signature palsu (Grafana k6)
make loadtest-webhook
```

---

## Panduan Alur Demo Portofolio (2–4 Menit)

Urutan demonstrasi berikut menampilkan seluruh 4 pilar rekayasa dalam satu alur berkesinambungan:

1. **Isolasi Multi-Tenant (30 dtk):** Login lewat *One-Click Role Switcher* sebagai Admin Kampus A (`kampus-a`), lalu pindah ke Admin Kampus B (`kampus-b`) — tunjukkan daftar pengguna, mata kuliah, dan kunci publik Ed25519 terisolasi penuh oleh PostgreSQL RLS.
2. **Simulator Pembayaran UKT & Syarat KRS (45 dtk):** Beralih ke Mahasiswa Kampus A -> coba ajukan KRS di `/krs` (ditolak `402` karena UKT `UNPAID`) -> buka `/billing` -> uji *Kirim Signature Palsu* (`401`), *Kirim 5 Webhook Duplikat Serentak* (tepat 1 `CREDIT` di buku besar), lalu kembali ke `/krs` dan ajukan kelas `IF201` (berhasil!).
3. **Uji Beban Konkurensi k6 (30 dtk):** Jalankan `make loadtest` di terminal — tunjukkan `40` `201 Created`, `460` `409 Conflict`, `0` `5xx` dengan `enrolled_count = 40`.
4. **State Machine Nilai, DAG Unlock & Transkrip QR Ed25519 (75 dtk):**
   * Setujui KRS `IF201` sebagai Dosen Wali (`/approvals`) -> input nilai di `/grades` (`DRAFT -> SUBMITTED`) -> setujui sebagai Admin Prodi (`APPROVED_PRODI`) -> kunci sebagai Admin Kampus (`LOCKED_ACADEMIC`) -> tunjukkan *Immutable Audit Log* JSONB dan terbukanya prasyarat `IF301`.
   * Beralih ke Mahasiswa -> buka `/transcripts` -> klik **Cetak Transkrip PDF Sekarang** (`202 Accepted` -> polling otomatis -> `COMPLETED`) -> unduh PDF ber-QR Code -> klik **Verifikasi Asli** di `/verify/:jobId` (tanpa login -> `VALID`), lalu klik **Uji Signature Palsu** (`INVALID_SIGNATURE`) dan/atau lakukan revisi pasca-kunci untuk memperlihatkan deteksi otomatis `TAMPERED_OR_OUTDATED`.

---

## Dokumentasi Lengkap

* [Product Requirements Document (`docs/PRD.md`)](./docs/PRD.md)
* [System Design & Technical Specification (`docs/DESIGN.md`)](./docs/DESIGN.md)
* [Task Breakdown & Execution Roadmap (`docs/ROADMAP.md`)](./docs/ROADMAP.md)
* [Benchmark & Concurrency Proof Report (`docs/BENCHMARK.md`)](./docs/BENCHMARK.md)
* [Load Testing Guide (`loadtest/README.md`)](./loadtest/README.md)
