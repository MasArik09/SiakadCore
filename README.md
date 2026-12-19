# SiakadCore

**Multi-Tenant Academic ERP & High-Concurrency Enrollment Engine** — portofolio *Software Engineering* skala produksi bergaya **Modular Monolith** (Go + PostgreSQL 16 RLS + Redis 7 + Next.js 15), dirancang untuk berjalan 100% lokal via Docker Compose dengan biaya operasional Rp0.

## 4 Pilar Rekayasa Utama

1. **Database-Level Multi-Tenant Isolation (PostgreSQL `FORCE ROW LEVEL SECURITY`)**  
   Seluruh layanan (`api` & `worker`) terhubung menggunakan role non-superuser (`siakad_app_user` dengan `NOBYPASSRLS`) dan menjalankan setiap kueri di dalam transaksi `WithTenantTx` (`SELECT set_config('app.current_tenant_id', $1, true)`). Kueri tanpa `WHERE tenant_id` tetap terisolasi penuh di level mesin database.
2. **High-Concurrency KRS Engine (Redis Lua + PostgreSQL `FOR UPDATE`)**  
   Menggabungkan validator prasyarat graf asiklik (**DAG — Algoritma Kahn**), validasi batas SKS dinamis berbasis IPS, *deterministic lock ordering*, gerbang kuota atomik **Redis Lua Script**, penguncian baris `SELECT ... FOR UPDATE`, dan *compensating rollback*.
3. **Immutable Tuition Billing & Payment Ledger (Fase 3)**  
   Buku besar *append-only* yang ditegakkan di level PostgreSQL (`GRANT SELECT, INSERT` + trigger immutability), *adapter* `PaymentProvider` dengan **Panel Simulator Payment Gateway** lokal, verifikasi HMAC-SHA256, idempotensi *webhook*, serta *Optimistic CAS Retry* untuk *race condition* `EXPIRED` vs `PAID`.
4. **Verifiable Academic Workflow & Cryptographic Transcripts (Fase 4)**  
   *State machine* penilaian (`DRAFT` -> `SUBMITTED` -> `APPROVED_PRODI` -> `LOCKED_ACADEMIC` <-> `GRADE_REVISION_REQUEST`), *immutable audit log* JSONB, cetak PDF asinkron via `Asynq`, dan QR Code bertanda tangan **Ed25519** dengan verifikasi publik + *live tamper detection*.

## Arsitektur Sistem

```mermaid
flowchart LR
    Web["Next.js 15 Frontend (:3000)"] -->|REST + JWT + X-Tenant-Code| API["Go Fiber API (:8080/8081)"]
    K6["Grafana k6 Loadtest"] -->|500 VU Burst| API
    API -->|Lua Atomic Quota + Asynq Enqueue| Redis[("Redis 7")]
    API -->|WithTenantTx + FORCE RLS| PG[("PostgreSQL 16 (siakad_app_user)")]
    Redis -->|Async Jobs & Cron| Worker["Go Asynq Worker"]
    Worker -->|WithTenantTx + FORCE RLS| PG
    Worker -->|Write Signed PDF| Vol[("Shared Volume: transcripts_data")]
    Vol -->|ABAC Download| API
```

## Progres & Bukti Verifikasi

| Fase | Status | Highlight Verifikasi |
| :--- | :--- | :--- |
| **Fase 1** — Fondasi, Docker Compose & Multi-Tenant RLS | Selesai | `TestRLSTenantIsolation` 100% lulus pada `MaxConns=1` (0 *context leak*); *One-Click Role Switcher* Kampus A & Kampus B. |
| **Fase 2** — Inti Akademik, DAG Validator, Mesin KRS & Hardening | Selesai | **k6 500 VU -> Kuota 40**: tepat `40` HTTP `201`, `460` HTTP `409`, `0` HTTP `5xx` (`p95 = 202.97ms`, **0 overbooking**, **0 deadlock**); DAG Kahn menolak siklus `422`; ABAC `admin_prodi` & `dosen wali` aktif. |
| **Fase 3** — Buku Besar UKT & Simulator Payment Gateway | Selesai | **k6 100 VU duplikat + 20 VU palsu**: `100` HTTP `200` (`1` diproses + `99` idempoten, tepat `1` baris `CREDIT`), `20` HTTP `401`, `0` `5xx` (`p95 = 81.56ms`); *immutable ledger* ditegakkan trigger + `REVOKE`; integrasi UKT `402` -> `PAID` -> KRS `201` aktif; regresi `krs_race.js` tetap `40/460`. |
| **Fase 4** — Alur Nilai, Transkrip QR Ed25519 & Portofolio | Berikutnya | *State machine* nilai, *audit log*, PDF asinkron, `/verify` publik (*dual tamper check*), `docs/BENCHMARK.md`. |

## Quickstart Lokal (Docker Compose)

1. Salin konfigurasi contoh (sesuaikan port jika `5432`, `6379`, atau `8080` sudah terpakai di mesin lokal):
   ```bash
   cp .env.example .env
   ```
2. Jalankan seluruh layanan (PostgreSQL, Redis, migrasi + seeder otomatis, Go API, Go Worker, Next.js Frontend):
   ```bash
   docker compose up -d --build
   ```
3. Buka antarmuka web di `http://localhost:3000` dan gunakan **One-Click Role Switcher** (password default seluruh akun demo: `Password123!`).

### Menjalankan Pengujian & Benchmark k6

```bash
# Jalankan seluruh unit test & integration test RLS (sesuaikan port PostgreSQL Anda)
make test

# Seed 500 mahasiswa sintetis + jalankan uji beban k6 perebutan 40 kursi kelas
make loadtest
```

## Dokumentasi Lengkap

* [Product Requirements Document (`docs/PRD.md`)](./docs/PRD.md)
* [System Design & Technical Specification (`docs/DESIGN.md`)](./docs/DESIGN.md)
* [Task Breakdown & Execution Roadmap (`docs/ROADMAP.md`)](./docs/ROADMAP.md)
* [Load Testing Guide (`loadtest/README.md`)](./loadtest/README.md)
