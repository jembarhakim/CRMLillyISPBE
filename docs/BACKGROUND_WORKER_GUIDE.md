# Panduan Background Worker & Scheduler (`cmd/worker`) — FND-03

CRM Lilly ISP sekarang memisahkan proses **Background Worker & Scheduler** ke binary mandiri [`cmd/worker`](../cmd/worker/main.go) menggunakan package [`internal/worker`](../internal/worker/runner.go).

## 1. Kenapa Dipisah?
- **Web API (`./myapp`)** tetap ringan melayani request HTTP & WebSocket.
- **Worker (`./worker`)** menjalankan tugas periodik & antrean retry secara terpisah, sehingga restart/lonjakan beban HTTP API tidak mengganggu jadwal tagihan, notifikasi WA, maupun job MikroTik.
- Semua hasil eksekusi & error job periodik dicatat ke tabel **`background_job_logs`**.

## 2. Daftar Worker & Job Aktif di `cmd/worker`
1. `notifications.StartWorker` — antrean WhatsApp dengan exponential backoff (`notifications` & `notification_logs`).
2. `services.StartRouterJobWorker` — antrean job MikroTik (`router_jobs`: `set_unpaid_scheduler`, `run_open_script`) dengan exponential backoff.
3. `recurring_invoices_and_reminders` — generator invoice berulang + pengingat tagihan H-3 / jatuh tempo / terlambat (tiap 1 menit).
4. `overdue_auto_isolation` — pengecekan & eksekusi auto-isolir Walled Garden pelanggan menunggak melewati grace period (`AUTO_ISOLATION_ENABLED=true`, `ISOLIR_GRACE_PERIOD_DAYS=3`).

## 3. Cara Menjalankan Terpisah di VPS (Docker Compose)
Image Docker sudah mem-build **keduanya** (`/app/myapp` dan `/app/worker`):
- Pada container API (`crm-backend`), set env `DISABLE_EMBEDDED_WORKERS=true`.
- Tambahkan service worker terpisah di `docker-compose.yml`:
  ```yaml
  crm-worker:
    image: sihiy1/crm-lilly-be:latest
    command: ["./worker"]
    env_file:
      - .env
    restart: always
  ```
*(Default `DISABLE_EMBEDDED_WORKERS=false` tetap dipertahankan jika VPS masih berjalan dengan 1 container agar backward-compatible.)*

## 4. Template Menambah Job Baru di `cmd/worker/main.go`
Daftarkan `worker.JobSpec` baru ke `worker.NewRunner(db, ...)`:

```go
worker.JobSpec{
    Name:           "nama_job_anda",
    Interval:       15 * time.Minute,
    MaxRetries:     3,
    BaseBackoff:    5 * time.Second, // retry: 5s -> 10s -> 20s
    RunImmediately: false,
    Run: func(ctx context.Context) (string, error) {
        // Jalankan logic job di sini
        processedCount := 10
        return fmt.Sprintf("processed=%d", processedCount), nil
    },
},
```

## 5. Checklist Environment Produksi (VPS `/opt/.env`)
- **`ROUTER_CREDENTIALS_KEY`** *(disarankan permanen, 32+ karakter acak)*: Kunci enkripsi AES-256-GCM untuk tabel `router_credentials`. Jangan hanya mengandalkan fallback `JWT_SECRET`, karena jika `JWT_SECRET` suatu saat dirotasi, kredensial router yang tersimpan tidak akan bisa didekripsi.
- **`NOC_ALERT_ENABLED`** *(default `true`)* & **`NOC_ALERT_COOLDOWN_SECONDS`** *(default `300` detik)*: Mengatur pengiriman alert NOC asinkron non-blocking dengan timeout Telegram 10 detik dan cooldown anti-spam per IP perangkat.
- **Prasyarat MikroTik sebelum `AUTO_ISOLATION_ENABLED=true`**:
  - Pastikan Firewall/NAT Walled Garden di MikroTik sudah memiliki rule untuk `src-address-list=ISOLIR` (atau nama sesuai `ISOLIR_ADDRESS_LIST`) agar pelanggan menunggak diarahkan ke halaman pengumuman/pembayaran.
  - Pastikan PPP Profile `ISOLIR` (atau sesuai `ISOLIR_PPP_PROFILE`) sudah tersedia jika menggunakan PPPoE.
  - Uji terlebih dahulu via tombol **Simulasi (Dry-Run)** di halaman `/dashboard/mikrotik` (`dry_run: true`) sebelum mengaktifkan `AUTO_ISOLATION_ENABLED=true` atau menjalankan mode Live.
