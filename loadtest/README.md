# Load Testing (Grafana k6)

Direktori ini menyimpan skrip uji beban konkurensi tinggi SiakadCore berbasis Grafana k6 (dijalankan via container resmi `grafana/k6` pada Docker network `siakadcore_default`, tanpa perlu instalasi lokal).

## 1. `krs_race.js` (Fase 2 — Aktif)
- **Skenario**: 500 *virtual users* (`loadtest-mhs-001` s.d. `500`) memanggil `POST /api/v1/krs/submit` pada detik yang sama untuk memperebutkan kelas `IF999 / RACE-A` berkuota **40 kursi**.
- **Kriteria Lulus**: tepat `40` HTTP `201 Created`, `460` HTTP `409 Conflict`, `0` HTTP `5xx`, PostgreSQL `enrolled_count = 40`, dan Redis sisa kuota `0`.
- **Cara Menjalankan**:
  ```bash
  make loadtest
  ```

## 2. `webhook_idempotency.js` (Fase 3 — Aktif)
- **Skenario**: 100 VU mengirim *webhook* pembayaran duplikat (HMAC-SHA256 valid + `provider_tx_id` identik) secara serentak + 20 VU mengirim *signature* palsu.
- **Kriteria Lulus**: tepat `100` HTTP `200` (`1` diproses + `99` idempoten), tepat `1` baris `CREDIT` tersimpan di `ledger_entries` (`0` *double-credit*), `20` HTTP `401 Unauthorized`, dan `0` HTTP `5xx`.
- **Cara Menjalankan**:
  ```bash
  make loadtest-webhook
  ```
