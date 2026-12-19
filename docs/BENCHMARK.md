# Benchmark & Concurrency Proof Report: SiakadCore

Dokumen ini merekam hasil pengujian beban (*load testing*) dan verifikasi integritas sistem **SiakadCore** secara empiris menggunakan **Grafana k6**, **PostgreSQL 16**, dan **Redis 7** pada lingkungan lokal Docker Compose.

---

## 1. Lingkungan Pengujian (*Test Environment*)

* **Tanggal Eksekusi:** 19 Desember 2026
* **Orkestrasi:** Docker Compose lokal (1 container Go Fiber API, 1 container Go Asynq Worker, 1 container PostgreSQL 16, 1 container Redis 7, 1 container Next.js 15)
* **Jaringan Uji:** Docker bridge network `siakadcore_default` (`grafana/k6` official container)
* **Role Database Aplikasi:** `siakad_app_user` (`NOSUPERUSER`, `NOBYPASSRLS`) dengan `FORCE ROW LEVEL SECURITY` aktif di seluruh tabel operasional.

---

## 2. Skenario 1 — High-Concurrency KRS Race (`loadtest/krs_race.js`)

### Tujuan & Desain Skenario
Mensimulasikan lonjakan trafik perebutan kursi kelas pada detik pembukaan KRS (*thundering herd*):
* **500 Virtual Users (VUs)** unik (`loadtest-mhs-001` s.d. `loadtest-mhs-500`), masing-masing telah di-*seed* dengan tagihan UKT berstatus `PAID` (beserta baris `DEBIT`/`CREDIT` pada `ledger_entries`).
* Seluruh 500 VU menembak `POST /api/v1/krs/submit` pada detik yang sama untuk memperebutkan 1 kelas uji `IF999 / RACE-A` (`99999999-9999-4999-8999-999999990040`) berkuota **40 kursi**.
* Setiap permintaan wajib melewati:
  1. Verifikasi JWT + `X-Tenant-Code` + `WithTenantTx` (`SET LOCAL app.current_tenant_id`).
  2. Validasi akademik pra-kunci (batas SKS dinamis berbasis IPS, duplikasi, bentrok jadwal, prasyarat DAG, dan status lunas UKT `PAID`).
  3. *Deterministic lock ordering* + **Redis Atomic Lua Gatekeeper** (`DECR` atomik).
  4. Transaksi PostgreSQL `SELECT ... FOR UPDATE ORDER BY id ASC` + `CHECK (enrolled_count <= quota)`.

### Hasil Metrik k6

| Metrik | Hasil Aktual | Target / Invariant | Status |
| :--- | :--- | :--- | :--- |
| **Total Requests** | `500` (`1,584.03 req/s`) | `500` | Lulus |
| **HTTP `201 Created` (`krs_enrolled_201`)** | **`40`** | Tepat `40` (sesuai kuota) | **Lulus (0 overbooking)** |
| **HTTP `409 Conflict` (`krs_conflict_409`)** | **`460`** | Tepat `460` (ditolak cepat oleh Redis Lua) | **Lulus** |
| **HTTP `5xx` / Deadlock (`krs_server_error_5xx`)** | **`0`** | `0` | **Lulus (0 deadlock)** |
| **Latensi Rata-rata (`avg`)** | `146.04 ms` | — | — |
| **Latensi Median (`med`)** | `137.57 ms` | — | — |
| **Latensi `p90`** | `176.02 ms` | — | — |
| **Latensi `p95`** | **`204.05 ms`** | `< 500 ms` | Lulus |
| **Latensi Maksimum (`max`)** | `256.29 ms` | — | — |
| **Durasi Total Burst 500 VU** | `0.3 s` | — | — |

### Bukti Basis Data & Redis Pasca-Uji

```sql
-- 1. Verifikasi kuota dan enrolled_count pada class_sections
SELECT id, section_code, quota, enrolled_count
FROM class_sections
WHERE id = '99999999-9999-4999-8999-999999990040';

-- Output aktual:
--                   id                  | section_code | quota | enrolled_count
-- --------------------------------------+--------------+-------+----------------
--  99999999-9999-4999-8999-999999990040 | RACE-A       |    40 |             40

-- 2. Verifikasi jumlah baris enrollments aktif
SELECT count(*) AS enrollments_count
FROM enrollments
WHERE class_section_id = '99999999-9999-4999-8999-999999990040'
  AND status <> 'DROPPED';

-- Output aktual:
--  enrollments_count
-- -------------------
--                 40
```

```text
# 3. Verifikasi sisa counter Redis
$ redis-cli GET "krs:quota:00f061c0-e039-46c5-a17e-4f20e423f354:99999999-9999-4999-8999-999999990040"
0
```

---

## 3. Skenario 2 — Webhook Payment Idempotency & Signature Hardening (`loadtest/webhook_idempotency.js`)

### Tujuan & Desain Skenario
Mensimulasikan serangan *replay* / *retry storm* dari *payment gateway* sekaligus percobaan pemalsuan tanda tangan HMAC-SHA256 pada endpoint publik tanpa JWT (`POST /api/v1/webhooks/payment`):
* **100 Virtual Users** mengirim *payload* webhook identik (`provider_tx_id` sama, HMAC-SHA256 valid) secara bersamaan untuk tagihan uji `UNPAID` sebesar `Rp4.500.000`.
* **20 Virtual Users** secara paralel mengirim *payload* dengan header `X-Payment-Signature` palsu.

### Hasil Metrik k6

| Metrik | Hasil Aktual | Target / Invariant | Status |
| :--- | :--- | :--- | :--- |
| **Total Requests** | `120` (`2,729.06 req/s`) | `120` | Lulus |
| **Webhook Sah `200 OK` (`webhook_valid_200`)** | **`100`** | `100` | Lulus |
| **Diproses Tepat Sekali (`webhook_processed_once`)** | **`1`** | Tepat `1` | **Lulus (0 double-credit)** |
| **Terdeteksi Idempoten (`webhook_idempotent_hits`)** | **`99`** | Tepat `99` | **Lulus** |
| **Signature Palsu Ditolak `401` (`webhook_forged_401`)** | **`20`** | Tepat `20` | **Lulus** |
| **HTTP `5xx` (`webhook_server_error_5xx`)** | **`0`** | `0` | **Lulus** |
| **Latensi Rata-rata (`avg`)** | `16.81 ms` | — | — |
| **Latensi Median (`med`)** | `5.95 ms` | — | — |
| **Latensi `p90`** | `34.57 ms` | — | — |
| **Latensi `p95`** | **`34.88 ms`** | `< 200 ms` | Lulus |
| **Latensi Maksimum (`max`)** | `38.12 ms` | — | — |

### Bukti Agregasi Immutable Append-Only Ledger

```sql
SELECT i.id, i.status, i.total_amount,
       count(l.id) FILTER (WHERE l.entry_type = 'DEBIT')  AS debit_rows,
       count(l.id) FILTER (WHERE l.entry_type = 'CREDIT') AS credit_rows,
       COALESCE(SUM(CASE
           WHEN l.entry_type = 'DEBIT'  THEN  l.amount
           WHEN l.entry_type = 'CREDIT' THEN -l.amount
           ELSE 0 END), 0) AS balance_due
FROM invoices i
JOIN ledger_entries l ON l.invoice_id = i.id
WHERE i.id = '03fb548c-8548-4a58-b060-1abbc7e854f9'
GROUP BY i.id, i.status, i.total_amount;

-- Output aktual:
--                   id                  | status | total_amount | debit_rows | credit_rows | balance_due
-- --------------------------------------+--------+--------------+------------+-------------+-------------
--  03fb548c-8548-4a58-b060-1abbc7e854f9 | PAID   |      4500000 |          1 |           1 |           0
```

---

## 4. Verifikasi Keamanan, RLS, Immutability & Kriptografi Ed25519

Seluruh pengujian otomatis Go (`go test -v ./...`) lulus 100% terhadap PostgreSQL 16 aktif (`MaxConns=1` untuk membuktikan 0 kebocoran konteks koneksi antar-transaksi):

| Domain Uji | Paket / Subtest | Hasil Verifikasi |
| :--- | :--- | :--- |
| **PostgreSQL `FORCE RLS` Multi-Tenant** | `internal/platform/db` (`TestRLSTenantIsolation`) | `SELECT * FROM users/tenants/academic_terms/invoices/transcript_jobs` tanpa `WHERE tenant_id` hanya mengembalikan baris tenant aktif; cross-tenant `INSERT` ditolak `SQLSTATE 42501`; pooled connection (`MaxConns=1`) bebas *context leak*. |
| **Database-Enforced Immutability** | `ledger_entries` & `audit_logs` | `UPDATE`/`DELETE` via `siakad_app_user` ditolak `SQLSTATE 42501` (`REVOKE`); bahkan via `superuser` tetap ditolak `SQLSTATE 55000` oleh trigger `prevent_append_only_mutation()`. |
| **Validator Prasyarat DAG (Kahn)** | `internal/modules/academic` (`TestValidateDAG`) | Menolak *self-loop*, siklus 2 simpul, siklus 3 simpul (`A -> B -> C -> A`), dan siklus komponen terpisah dengan `422 Unprocessable Entity`. |
| **State Machine Nilai & Ed25519 PDF** | `internal/modules/grading` | Transisi ilegal (`DRAFT -> LOCKED_ACADEMIC`) ditolak `422`; `LOCKED_ACADEMIC` otomatis menyinkronkan ke `student_completed_courses`; PDF QR Ed25519 (`4.6 KB`) terverifikasi `VALID` di `/api/v1/verify/:job_id`, menolak `?sig=` palsu (`INVALID_SIGNATURE`), dan langsung mendeteksi `TAMPERED_OR_OUTDATED` saat nilai terkunci di database berubah pasca-cetak. |

---

## 5. Cara Mereproduksi Benchmark Secara Lokal

```bash
# 1. Jalankan seluruh stack lokal
docker compose up -d --build

# 2. Jalankan seluruh unit test & integration test RLS (sesuaikan port PostgreSQL pada .env)
make test

# 3. Jalankan benchmark 500 VU perebutan 40 kursi KRS
make loadtest

# 4. Jalankan benchmark 100 VU duplikat webhook + 20 VU signature palsu
make loadtest-webhook
```
