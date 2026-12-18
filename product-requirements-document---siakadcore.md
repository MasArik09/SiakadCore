# Product Requirements Document (PRD): SiakadCore

**Nama Proyek:** SiakadCore (Multi-Tenant Academic ERP & High-Concurrency Enrollment Engine)\
**Tipe Produk:** Web App / B2B SaaS Full-Stack (Modular Monolith)\
**Tujuan Utama:** Portofolio *Software Engineering* skala produksi (Biaya operasional Rp0, demo & pengujian berbasis lokal via Docker Compose)\
**Status Dokumen:** Draft v1.0

---

## 1. Ringkasan Eksekutif

**SiakadCore** adalah sistem informasi akademik (SIAKAD) berbasis *multi-tenant* SaaS yang dirancang untuk melayani banyak perguruan tinggi sekaligus di atas satu basis kode dan satu instans basis data.

Berbeda dari aplikasi SIAKAD konvensional yang hanya berfokus pada CRUD formulir dasar, SiakadCore dirancang khusus untuk memecahkan empat masalah rekayasa perangkat lunak paling kritis di dunia akademik nyata:

1. **Isolasi Data Antar-Kampus:** Mencegah kebocoran data lintas kampus pada tingkat mesin basis data menggunakan PostgreSQL Row-Level Security (RLS).
2. **Lonjakan Trafik KRS (High-Concurrency):** Menjamin tidak terjadinya *overbooking* kuota kelas dan *deadlock* basis data saat ratusan mahasiswa mengambil kelas pada detik yang sama.
3. **Konsistensi Transaksi UKT:** Mengganti pembaruan saldo langsung dengan buku besar permanen (*append-only ledger*) serta penanganan *webhook* pembayaran yang idempoten.
4. **Integritas Data Akademik Jangka Panjang:** Mendukung *versioning* kurikulum, alur persetujuan nilai berjenjang dengan *audit log*, serta penerbitan transkrip PDF asinkron yang dapat diverifikasi secara kriptografis melalui QR Code.

---

## 2. Arsitektur & Tech Stack

Sistem dibangun menggunakan pola **Modular Monolith** untuk menjaga konsistensi transaksi ACID lintas modul (seperti sinkronisasi status lunas UKT dengan hak akses KRS) tanpa menambah kerumitan *distributed transaction* yang tidak perlu.

| Komponen | Teknologi | Alasan Teknis |
| :--- | :--- | :--- |
| **Backend API** | Go (Fiber) + `pgx/v5` | *Goroutine* ringan untuk menahan konkurensi tinggi pada modul KRS; kontrol transaksi & *connection pool* PostgreSQL yang presisi. |
| **Background Worker** | Go + `hibiken/asynq` (Redis) | Memproses pekerjaan berat (cetak PDF transkrip, *cron* kedaluwarsa tagihan) secara asinkron tanpa memblokir respons HTTP. |
| **Frontend** | Next.js (App Router, TypeScript) | Mendukung *type-safety*, Tailwind CSS, TanStack Query untuk manajemen *state* API, serta React Hook Form + Zod. |
| **Database Utama** | PostgreSQL 16 | Mendukung Row-Level Security (RLS), transaksi ACID ketat, JSONB untuk *audit log*, dan *partial unique index*. |
| **Cache & Queue** | Redis 7 | Berfungsi sebagai *atomic gatekeeper* kuota KRS (via Lua Script), *rate limiter*, dan *broker* antrean *worker*. |
| **Integrasi Pembayaran** | `PaymentProvider` Adapter Pattern | Memisahkan logika buku besar dari vendor; menggunakan **Internal Mock Simulator** untuk pengujian lokal/offline, dan siap dipasang *adapter* Midtrans/Xendit Sandbox. |
| **Infrastruktur & Uji Beban** | Docker Compose & Grafana k6 | Menjamin seluruh layanan dapat dijalankan ulang secara lokal dengan satu perintah serta memungkinkan *load testing* terukur. |

---

## 3. Peran Pengguna & Matriks Hak Akses (RBAC + ABAC)

Sistem menerapkan gabungan **RBAC** (hak akses berbasis peran) dan **ABAC** (hak akses berbasis atribut relasi data) yang selalu terikat pada `tenant_id` aktif.

| Peran (`role`) | Cakupan Akses | Contoh Aturan ABAC |
| :--- | :--- | :--- |
| **Super Admin** | Mengelola pendaftaran kampus baru (*tenant provisioning*) dan konfigurasi global. | Dapat menonaktifkan *tenant* tertentu tanpa mengakses detail nilai mahasiswa secara langsung. |
| **Admin Kampus** | Mengelola struktur fakultas/prodi, periode akademik, tagihan UKT, dan penguncian nilai akhir. | Hanya dapat melihat dan mengubah data di dalam `tenant_id` kampusnya sendiri. |
| **Admin Prodi** | Mengelola kurikulum, mata kuliah, prasyarat (DAG), kelas/kuota, dan persetujuan nilai tingkat prodi. | Hanya dapat mengelola kelas dan kurikulum yang memiliki `program_study_id` sesuai miliknya. |
| **Dosen Wali / Pengajar** | Menyetujui/menolak pengajuan KRS mahasiswa bimbingan serta menginput nilai mata kuliah yang diampu. | Hanya dapat menyetujui KRS mahasiswa yang memiliki `advisor_id == dosen.id`, dan hanya menginput nilai kelas yang diajarnya. |
| **Mahasiswa** | Melihat tagihan UKT, melakukan simulasi pembayaran, mengisi KRS, melihat KHS, dan meminta cetak transkrip. | Hanya dapat melihat dan memodifikasi data milik `student_id` dirinya sendiri. |

---

## 4. Rincian Modul & Kebutuhan Fungsional

### Modul 1: Tenant Isolation & Access Control

* **F-1.1 Multi-Tenant Context:** Identitas kampus dideteksi dari subdomain/header permintaan dan diverifikasi terhadap klaim JWT.
* **F-1.2 Database-Level Isolation:** Setiap transaksi HTTP wajib mengeksekusi `SET LOCAL app.current_tenant_id` sebelum menjalankan kueri apa pun agar kebijakan PostgreSQL RLS aktif secara otomatis.
* **F-1.3 Autentikasi & Keamanan Sesi:** Login menggunakan JWT (Access Token + Refresh Token) dengan *hashing* kata sandi Argon2id atau bcrypt.

### Modul 2: High-Concurrency KRS Engine

* **F-2.1 Validasi Prasyarat (DAG):** Saat Admin Prodi menyusun prasyarat mata kuliah, sistem memvalidasi struktur graf (*Topological Sort*) untuk menolak ketergantungan melingkar (*circular dependency*). Saat mahasiswa mendaftar, sistem memverifikasi seluruh prasyarat telah lulus.
* **F-2.2 Validasi Akademik Pra-Kunci:** Memeriksa status pembayaran UKT (aktif/lunas), batas maksimum SKS berdasarkan IPS semester sebelumnya, dan deteksi bentrok jadwal (`start_a < end_b AND start_b < end_a`).
* **F-2.3 Kontrol Konkurensi Kuota:**
  * Menggunakan **Redis Atomic Lua Script** sebagai gerbang awal penahan lonjakan trafik (menolak `409 Conflict` seketika jika kuota habis tanpa membebani PostgreSQL).
  * Menggunakan *Pessimistic Locking* (`SELECT ... FOR UPDATE`) di PostgreSQL untuk penulisan permanen.
  * Menerapkan *deterministic lock ordering* (mengurutkan `class_section_id` secara menaik sebelum mengunci) untuk mencegah *database deadlock* pada pengisian banyak kelas sekaligus.
  * Menerapkan *compensating rollback* ke Redis jika transaksi PostgreSQL gagal.

### Modul 3: Immutable Tuition Billing & Payment Ledger

* **F-3.1 Append-Only Ledger:** Seluruh tagihan (`DEBIT`), pembayaran (`CREDIT`), dan koreksi kesalahan (`REVERSAL`) dicatat sebagai baris transaksi permanen di `ledger_entries`. Saldo tagihan dihitung dari agregasi buku besar, bukan menimpa kolom angka.
* **F-3.2 PaymentProvider Interface:** Kontrak antarmuka (`CreateInvoice`, `VerifyWebhook`) yang memisahkan modul keuangan dari penyedia pembayaran.
* **F-3.3 Idempotensi Webhook:** Setiap notifikasi pembayaran wajib membawa `provider_tx_id` dan tanda tangan HMAC-SHA256. Basis data menerapkan *unique constraint* pada `(tenant_id, provider_tx_id)` agar pengiriman ulang *webhook* tidak menyebabkan saldo ganda.
* **F-3.4 Penanganan Race Condition (Expiry vs Payment):** Jika pembayaran sah masuk setelah tagihan telanjur berstatus `EXPIRED` oleh *cron job*, sistem mencatat dana masuk dengan status `LATE_PAYMENT_REVIEW` agar tidak terjadi kehilangan jejak uang.

### Modul 4: Curriculum Versioning, Academic Workflow & Verifiable Transcript

* **F-4.1 Versioning Kurikulum:** Mahasiswa terikat pada `curriculum_version_id` angkatannya. Perubahan kurikulum baru tidak mengubah histori mahasiswa lama; mata kuliah yang dihapus dipetakan melalui tabel `course_equivalencies`.
* **F-4.2 State Machine Penilaian & Audit Log:** Status nilai bergerak searah: `DRAFT` $\rightarrow$ `SUBMITTED` $\rightarrow$ `APPROVED_PRODI` $\rightarrow$ `LOCKED_ACADEMIC`. Perubahan pasca-kunci wajib melalui alur `GRADE_REVISION_REQUEST`. Setiap perubahan tercatat di `audit_logs` (berisi `actor_id`, *payload* sebelum/sesudah dalam JSONB, IP, dan *timestamp*).
* **F-4.3 Pipeline Transkrip PDF & Verifikasi Kriptografis:**
  * Permintaan cetak transkrip diproses asinkron oleh *background worker* (`Asynq`).
  * *Worker* menghitung *hash* SHA-256 dari data kanonis transkrip, menandatanganinya dengan kunci privat **Ed25519** milik kampus, dan menanamkan URL verifikasi ke dalam QR Code pada PDF.
  * Halaman publik `/verify` memvalidasi tanda tangan digital secara instan tanpa perlu login.

### Modul 5: Fitur Khusus Demo & Portofolio (Local-First)

* **F-5.1 One-Click Role Switcher:** Tombol pintas pada halaman login untuk berpindah akun demo secara cepat (Admin Kampus A, Admin Kampus B, Dosen Wali, Mahasiswa) guna membuktikan isolasi *multi-tenant* secara langsung.
* **F-5.2 Panel Simulator Payment Gateway:** Antarmuka pengujian lokal bawaan yang menyediakan tombol aksi: *Trigger Pembayaran Sukses*, *Kirim 5 Webhook Duplikat Serentak*, *Simulasi Pembayaran Setelah Expired*, dan *Kirim Signature Palsu*.
* **F-5.3 Seeder Realistis & Skrip Benchmark k6:** Menyediakan skrip *seeding* otomatis (2 kampus, puluhan kelas, ratusan akun mahasiswa) serta skrip k6 siap jalan untuk menguji perebutan 40 kursi kelas oleh 500 *virtual users*.

---

## 5. Kebutuhan Non-Fungsional (NFR)

1. **Integritas Data & Konkurensi:** Nol kasus *overbooking* (`enrolled_count <= quota`) dan nol kasus saldo ganda (*double-credit*) di bawah pengujian beban k6.
2. **Isolasi Multi-Tenant:** Kueri tanpa klausa `WHERE tenant_id` di level aplikasi tetap tidak boleh mengembalikan data *tenant* lain berkat kebijakan PostgreSQL RLS.
3. **Reproduksibilitas Lokal:** Seluruh sistem (API, Worker, Frontend, PostgreSQL, Redis) harus dapat dijalankan dari nol di mesin lokal hanya dengan `docker compose up` diikuti migrasi dan *seeding* otomatis.
4. **Dokumentasi Portofolio:** Repositori dilengkapi `README.md` terstruktur, *Architecture Decision Record* (ADR), laporan `BENCHMARK.md` hasil uji k6, serta video demo singkat (2–4 menit) yang memperlihatkan seluruh skenario kritis.

---

## 6. Peta Jalan Pengerjaan Berbasis Fase (Milestones)

Pengerjaan dibagi menjadi 4 fase *vertical slice* agar di setiap akhir fase selalu ada sistem yang berjalan utuh:

* **Fase 1 — Fondasi & Isolasi Multi-Tenant:** Setup Docker Compose, struktur *Modular Monolith* Go, migrasi PostgreSQL, implementasi RLS + `SET LOCAL` middleware, autentikasi JWT, dan *One-Click Role Switcher* dasar.
* **Fase 2 — Inti Akademik & Mesin KRS High-Concurrency:** Implementasi *curriculum versioning*, validator prasyarat DAG, mesin KRS (Redis Lua Script + PostgreSQL `FOR UPDATE` + *lock ordering*), serta pengujian beban pertama memakai k6.
* **Fase 3 — Buku Besar UKT & Simulator Pembayaran:** Implementasi *append-only ledger*, `PaymentProvider` *adapter*, Panel Simulator Payment Gateway, verifikasi HMAC-SHA256, uji idempotensi *webhook*, dan integrasi status lunas ke syarat KRS.
* **Fase 4 — Alur Nilai, Transkrip QR & Finalisasi Portofolio:** Implementasi *state machine* penilaian, *audit log*, *background worker* cetak PDF transkrip ber-QR Ed25519, halaman verifikasi publik `/verify`, dokumentasi `BENCHMARK.md`, dan perekaman video demo.