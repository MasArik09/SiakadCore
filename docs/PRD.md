# Product Requirements Document (PRD): SiakadCore

**Nama Proyek:** SiakadCore (Multi-Tenant Academic ERP & High-Concurrency Enrollment Engine)  
**Tipe Produk:** Web App / B2B SaaS Full-Stack (Modular Monolith)  
**Tujuan Utama:** Portofolio *Software Engineering* skala produksi (Biaya operasional Rp0, demo & pengujian berbasis lokal via Docker Compose)  
**Status Dokumen:** v1.1 (Architecture Hardened)  
**Dokumen Terkait:** [System Design (`docs/DESIGN.md`)](./DESIGN.md) · [Execution Roadmap (`docs/ROADMAP.md`)](./ROADMAP.md)

---

## 1. Ringkasan Eksekutif

**SiakadCore** adalah sistem informasi akademik (SIAKAD) berbasis *multi-tenant* SaaS yang dirancang untuk melayani banyak perguruan tinggi sekaligus di atas satu basis kode dan satu instans basis data.

Berbeda dari aplikasi SIAKAD konvensional yang hanya berfokus pada CRUD formulir dasar, SiakadCore dirancang khusus untuk memecahkan empat masalah rekayasa perangkat lunak paling kritis di dunia akademik nyata:

1. **Isolasi Data Antar-Kampus:** Mencegah kebocoran data lintas kampus pada tingkat mesin basis data menggunakan PostgreSQL Row-Level Security (`FORCE ROW LEVEL SECURITY`) dengan role non-superuser (`siakad_app_user`).
2. **Lonjakan Trafik KRS (High-Concurrency):** Menjamin tidak terjadinya *overbooking* kuota kelas dan *deadlock* basis data saat ratusan mahasiswa mengambil kelas pada detik yang sama.
3. **Konsistensi Transaksi UKT:** Mengganti pembaruan saldo langsung dengan buku besar permanen (*database-enforced immutable append-only ledger*) serta penanganan *webhook* pembayaran yang idempoten dan tahan *race condition*.
4. **Integritas Data Akademik Jangka Panjang:** Mendukung *versioning* kurikulum, alur persetujuan nilai berjenjang dengan *immutable audit log*, serta penerbitan transkrip PDF asinkron yang diverifikasi secara kriptografis (Ed25519 + deteksi *tampering* langsung terhadap data nilai aktif) melalui QR Code.

---

## 2. Arsitektur & Tech Stack

Sistem dibangun menggunakan pola **Modular Monolith** untuk menjaga konsistensi transaksi ACID lintas modul (seperti sinkronisasi status lunas UKT dengan hak akses KRS) tanpa menambah kerumitan *distributed transaction* yang tidak perlu.

| Komponen | Teknologi | Alasan Teknis |
| :--- | :--- | :--- |
| **Backend API** | Go (Fiber) + `pgx/v5` | *Goroutine* ringan untuk menahan konkurensi tinggi pada modul KRS; kontrol transaksi & *connection pool* PostgreSQL yang presisi. |
| **Background Worker** | Go + `hibiken/asynq` (Redis) | Memproses pekerjaan berat (cetak PDF transkrip, *cron* kedaluwarsa tagihan) secara asinkron tanpa memblokir respons HTTP. |
| **Frontend** | Next.js (App Router, TypeScript) | Mendukung *type-safety*, Tailwind CSS, TanStack Query untuk manajemen *state* API, serta validasi formulir terstruktur. |
| **Database Utama** | PostgreSQL 16 | Mendukung Row-Level Security (RLS), transaksi ACID ketat, JSONB untuk *audit log*, trigger immutability, dan *partial unique index*. |
| **Cache & Queue** | Redis 7 | Berfungsi sebagai *atomic gatekeeper* kuota KRS (via Lua Script) dan *broker* antrean *worker* `Asynq`. |
| **Integrasi Pembayaran** | `PaymentProvider` Adapter Pattern | Memisahkan logika buku besar dari vendor; menggunakan **Internal Mock Simulator** untuk pengujian lokal/offline, dan siap dipasang *adapter* Midtrans/Xendit Sandbox. |
| **Infrastruktur & Uji Beban** | Docker Compose & Grafana k6 | Menjamin seluruh layanan dapat dijalankan ulang secara lokal dengan satu perintah serta memungkinkan *load testing* terukur untuk KRS maupun idempotensi *webhook*. |

---

## 3. Peran Pengguna & Matriks Hak Akses (RBAC + ABAC)

Sistem menerapkan gabungan **RBAC** (hak akses berbasis peran) dan **ABAC** (hak akses berbasis atribut relasi data) yang selalu terikat pada `tenant_id` aktif.

| Peran (`role`) | Cakupan Akses | Contoh Aturan ABAC |
| :--- | :--- | :--- |
| **Super Admin** | Mengelola pendaftaran kampus baru (*tenant provisioning*) dan konfigurasi global. | Dapat menonaktifkan *tenant* tertentu tanpa mengakses detail nilai mahasiswa secara langsung. |
| **Admin Kampus** | Mengelola struktur fakultas/prodi, periode akademik (`academic_terms`), tagihan UKT, dan penguncian nilai akhir. | Hanya dapat melihat dan mengubah data di dalam `tenant_id` kampusnya sendiri. |
| **Admin Prodi** | Mengelola kurikulum, mata kuliah, prasyarat (DAG), kelas/kuota, dan persetujuan nilai tingkat prodi. | Hanya dapat mengelola kurikulum, mata kuliah, prasyarat, dan kelas yang memiliki `program_study_id` sesuai miliknya (`claims.ProgramStudyID`). |
| **Dosen Wali / Pengajar** | Menyetujui/menolak pengajuan KRS mahasiswa bimbingan serta menginput nilai mata kuliah yang diampu. | Hanya dapat menyetujui/drop KRS mahasiswa yang memiliki `advisor_id == dosen.id`, dan hanya menginput nilai kelas yang diajarnya. |
| **Mahasiswa** | Melihat tagihan UKT, melakukan simulasi pembayaran, mengisi KRS, melihat KHS, dan meminta/mengunduh cetak transkrip. | Hanya dapat melihat, mengunduh, dan memodifikasi data milik `student_id` dirinya sendiri. |

---

## 4. Rincian Modul & Kebutuhan Fungsional

### Modul 1: Tenant Isolation & Access Control

* **F-1.1 Multi-Tenant Context:** Identitas kampus dideteksi dari header permintaan (`X-Tenant-Code`) dan diverifikasi terhadap klaim JWT (`403 Forbidden` jika tidak cocok).
* **F-1.2 Database-Level Isolation:** Setiap transaksi HTTP dan *background job* wajib mengeksekusi `SELECT set_config('app.current_tenant_id', $1, true)` (`SET LOCAL`) di dalam `WithTenantTx` sebelum menjalankan kueri apa pun agar kebijakan PostgreSQL `FORCE ROW LEVEL SECURITY` aktif secara otomatis.
* **F-1.3 Autentikasi & Keamanan Sesi:** Login menggunakan JWT (Access Token + Refresh Token yang memuat `tenant_id`, `role`, dan `program_study_id`) dengan *hashing* kata sandi bcrypt/Argon2id.

### Modul 2: High-Concurrency KRS Engine

* **F-2.1 Validasi Prasyarat (DAG):** Saat Admin Prodi/Kampus menyusun prasyarat mata kuliah, sistem mengunci baris kurikulum terkait dan memvalidasi struktur graf (*Topological Sort* — Algoritma Kahn) untuk menolak ketergantungan melingkar (*circular dependency*, `422 Unprocessable Entity`). Saat mahasiswa mendaftar, sistem memverifikasi seluruh prasyarat (termasuk ekuivalensi lintas versi kurikulum) telah lulus.
* **F-2.2 Validasi Akademik Pra-Kunci:**
  * Memeriksa status pembayaran UKT (`PAID`) pada semester aktif (`academic_terms.is_active = TRUE`) — diaktifkan pada Fase 3.
  * Memeriksa batas maksimum SKS dinamis berdasarkan `last_ips` semester sebelumnya:
    * `IPS >= 3.00` (atau mahasiswa baru `last_ips IS NULL`): maks **24 SKS**
    * `2.50 <= IPS < 3.00`: maks **21 SKS**
    * `2.00 <= IPS < 2.50`: maks **18 SKS**
    * `IPS < 2.00`: maks **15 SKS**
  * Mendeteksi bentrok jadwal (`start_a < end_b AND start_b < end_a`) serta mengizinkan pengambilan ulang kelas yang sebelumnya berstatus `DROPPED`.
* **F-2.3 Kontrol Konkurensi Kuota:**
  * Menggunakan **Redis Atomic Lua Script** sebagai gerbang awal penahan lonjakan trafik (menolak `409 Conflict` seketika jika kuota habis tanpa membebani PostgreSQL).
  * Menggunakan *Pessimistic Locking* (`SELECT ... FOR UPDATE`) di PostgreSQL untuk penulisan permanen.
  * Menerapkan *deterministic lock ordering* (mengurutkan `class_section_id` secara menaik sebelum mengunci) untuk mencegah *database deadlock* pada pengisian banyak kelas sekaligus.
  * Menerapkan *compensating rollback* (`INCR`) ke Redis dengan *detached timeout* jika transaksi PostgreSQL gagal, serta *self-healing quota sync* dari PostgreSQL saat kelas di-`DROPPED`.

### Modul 3: Immutable Tuition Billing & Payment Ledger

* **F-3.1 Database-Enforced Append-Only Ledger:** Seluruh tagihan (`DEBIT`), pembayaran (`CREDIT`), dan koreksi kesalahan (`REVERSAL`) dicatat sebagai baris transaksi permanen di `ledger_entries`. Role aplikasi `siakad_app_user` hanya memiliki izin `SELECT, INSERT` (tanpa `UPDATE`/`DELETE`) ditambah trigger PostgreSQL penolak mutasi. Saldo tagihan dihitung dari agregasi buku besar, bukan menimpa kolom angka.
* **F-3.2 PaymentProvider Interface:** Kontrak antarmuka (`CreateInvoice`, `VerifyWebhook`) yang memisahkan modul keuangan dari penyedia pembayaran. Payload *webhook* menyertakan `tenant_id` di dalam *raw body* yang ditandatangani HMAC-SHA256 agar resolusi konteks RLS berjalan aman tanpa JWT.
* **F-3.3 Idempotensi Webhook:** Setiap notifikasi pembayaran wajib membawa `provider_tx_id` dan tanda tangan HMAC-SHA256. Basis data menerapkan *partial unique index* pada `(tenant_id, provider_tx_id)` agar pengiriman ulang *webhook* serentak tidak menyebabkan saldo ganda.
* **F-3.4 Penanganan Race Condition (Expiry vs Payment):** Menggunakan *optimistic locking* (`version`) dengan pola *CAS re-read loop*. Jika pembayaran sah masuk tepat saat atau setelah tagihan berstatus `EXPIRED` oleh *cron job*, sistem tetap mencatat `CREDIT` dan mengarahkan status tagihan ke `LATE_PAYMENT_REVIEW` agar tidak terjadi kehilangan jejak uang.

### Modul 4: Curriculum Versioning, Academic Workflow & Verifiable Transcript

* **F-4.1 Versioning Kurikulum:** Mahasiswa terikat pada `curriculum_version_id` angkatannya serta memiliki `nim` unik per kampus. Perubahan kurikulum baru tidak mengubah histori mahasiswa lama; mata kuliah yang diganti dipetakan melalui tabel `course_equivalencies`.
* **F-4.2 State Machine Penilaian & Immutable Audit Log:** Status nilai bergerak mengikuti alur ketat: `DRAFT` -> `SUBMITTED` -> `APPROVED_PRODI` -> `LOCKED_ACADEMIC`. Perubahan pasca-kunci wajib melalui alur `GRADE_REVISION_REQUEST` (`LOCKED_ACADEMIC` -> `GRADE_REVISION_REQUEST` -> disetujui kembali ke `LOCKED_ACADEMIC` atau ditolak kembali ke `LOCKED_ACADEMIC`). Saat mencapai `LOCKED_ACADEMIC`, nilai lulus otomatis disinkronkan ke `student_completed_courses` untuk acuan prasyarat DAG. Setiap transisi tercatat permanen di `audit_logs` (ber-trigger *immutable*, berisi `actor_id`, `before_state`/`after_state` JSONB, IP, dan *timestamp*).
* **F-4.3 Pipeline Transkrip PDF & Verifikasi Kriptografis Ganda:**
  * Permintaan cetak transkrip diproses asinkron oleh *background worker* (`Asynq`) yang menulis PDF ke *shared volume* agar dapat diunduh melalui API (`GET /api/v1/transcripts/:job_id/download`).
  * *Worker* menyimpan snapshot `canonical_payload` JSONB, menghitung *hash* SHA-256, menandatanganinya dengan kunci privat **Ed25519** milik kampus, dan menanamkan URL verifikasi ke dalam QR Code pada PDF.
  * Halaman publik `/verify` menjalankan **verifikasi ganda** tanpa login: (1) validasi matematis tanda tangan Ed25519 terhadap `canonical_payload` + menampilkan isi transkrip sah di layar, dan (2) *live tamper check* dengan menghitung ulang SHA-256 dari baris `grades` (`LOCKED_ACADEMIC`) aktif saat ini sehingga manipulasi nilai ilegal di database langsung terdeteksi (`TAMPERED`).

### Modul 5: Fitur Khusus Demo & Portofolio (Local-First)

* **F-5.1 One-Click Role Switcher:** Tombol pintas pada halaman login dan *app shell* untuk berpindah akun demo secara cepat (Admin Kampus A, Admin Prodi, Dosen Wali, Mahasiswa di Kampus A & B) guna membuktikan isolasi *multi-tenant* dan RBAC/ABAC secara langsung.
* **F-5.2 Panel Simulator Payment Gateway:** Antarmuka pengujian lokal bawaan yang diawali dengan tagihan semester aktif Mahasiswa demo berstatus **`UNPAID`** (sehingga penolakan KRS sebelum bayar UKT langsung dapat didemonstrasikan), serta menyediakan tombol aksi: *Trigger Pembayaran Sukses*, *Kirim 5 Webhook Duplikat Serentak*, *Simulasi Pembayaran Setelah Expired*, *Kirim Signature Palsu*, dan *Reset / Terbitkan Ulang Tagihan (`UNPAID`)*.
* **F-5.3 Seeder Realistis & Skrip Benchmark k6:** Menyediakan skrip *seeding* otomatis (2 kampus, semester aktif, kelas, akun demo) serta 2 skrip k6 siap jalan: `loadtest/krs_race.js` (500 VU berebut 40 kursi dengan 500 akun sintetis bertagihan UKT `PAID`) dan `loadtest/webhook_idempotency.js` (100 VU menembak *webhook* duplikat serentak).

---

## 5. Kebutuhan Non-Fungsional (NFR)

1. **Integritas Data & Konkurensi:** Nol kasus *overbooking* (`enrolled_count <= quota`) dan nol kasus saldo ganda (*double-credit*) di bawah pengujian beban k6 (`krs_race.js` dan `webhook_idempotency.js`).
2. **Isolasi Multi-Tenant:** Kueri tanpa klausa `WHERE tenant_id` di level aplikasi tetap tidak boleh mengembalikan data *tenant* lain berkat kebijakan PostgreSQL `FORCE ROW LEVEL SECURITY`.
3. **Reproduksibilitas Lokal:** Seluruh sistem (API, Worker, Frontend, PostgreSQL, Redis) harus dapat dijalankan dari nol di mesin lokal hanya dengan `docker compose up` diikuti migrasi dan *seeding* otomatis.
4. **Dokumentasi Portofolio:** Repositori dilengkapi `README.md` root, spesifikasi arsitektur di `docs/`, *Architecture Decision Record* (ADR), laporan `BENCHMARK.md` hasil uji k6, serta video demo singkat (2–4 menit) yang memperlihatkan seluruh skenario kritis.

---

## 6. Peta Jalan Pengerjaan Berbasis Fase (Milestones)

Pengerjaan dibagi menjadi 4 fase *vertical slice* agar di setiap akhir fase selalu ada sistem yang berjalan utuh:

* **Fase 1 — Fondasi & Isolasi Multi-Tenant:** Setup Docker Compose, struktur *Modular Monolith* Go, migrasi PostgreSQL, implementasi RLS + `SET LOCAL` middleware, autentikasi JWT, dan *One-Click Role Switcher* dasar.
* **Fase 2 — Inti Akademik, Mesin KRS High-Concurrency & Hardening:** Implementasi *curriculum versioning*, validator prasyarat DAG, mesin KRS (Redis Lua Script + PostgreSQL `FOR UPDATE` + *lock ordering*), uji beban k6 `krs_race.js`, serta *hardening* `academic_terms`, batas SKS berbasis IPS, ABAC `admin_prodi`, dan retake kelas `DROPPED`.
* **Fase 3 — Buku Besar UKT & Simulator Pembayaran:** Implementasi *database-enforced append-only ledger*, `PaymentProvider` *adapter*, Panel Simulator Payment Gateway (default demo `UNPAID` + tombol reset), verifikasi HMAC-SHA256, CAS retry *Expiry vs Payment*, integrasi status lunas UKT ke syarat KRS (+ *seed* `PAID` untuk 500 akun loadtest), serta uji beban k6 `webhook_idempotency.js`.
* **Fase 4 — Alur Nilai, Transkrip QR Ed25519 & Finalisasi Portofolio:** Implementasi *state machine* penilaian (termasuk `GRADE_REVISION_REQUEST` & sinkronisasi ke `student_completed_courses`), *immutable audit log*, *background worker* cetak PDF transkrip ber-QR Ed25519 di *shared volume*, halaman verifikasi publik `/verify` (*dual tamper detection*), dokumentasi `BENCHMARK.md`, dan perekaman video demo.
