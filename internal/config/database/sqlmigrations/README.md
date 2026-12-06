# Embedded SQL Migrations (`sqlmigrations/`)

Semua file `*.sql` di folder ini otomatis di-embed ke dalam binary Go melalui `//go:embed sqlmigrations/*.sql` pada [sql_migrations.go](../sql_migrations.go), sehingga otomatis ikut terbawa saat build Docker & deploy ke VPS tanpa perlu menjalankan SQL manual.

## Aturan Penamaan & Penulisan
1. **Urutan nama file**: gunakan prefix angka 4 digit berurutan, contoh:
   - `0001_tahap1_audit_and_payment_refs.sql`
   - `0002_nama_perubahan_berikutnya.sql`
2. **Satu kali eksekusi**: runner mencatat nama file dan SHA-256 checksum di tabel `schema_migrations`. File yang sudah tercatat tidak akan dijalankan ulang pada deploy berikutnya (jangan mengubah isi file migrasi yang sudah ter-deploy ke VPS — buat file nomor baru).
3. **Kompatibel MySQL 5.7/8.0 & MariaDB**:
   - Gunakan `CREATE TABLE IF NOT EXISTS ...` untuk tabel baru.
   - Untuk `ALTER TABLE ADD COLUMN` atau `CREATE INDEX`, gunakan pengecekan `INFORMATION_SCHEMA` + `PREPARE` / `EXECUTE` agar tetap aman di MySQL maupun MariaDB (hindari sintaks khusus MariaDB `ADD COLUMN IF NOT EXISTS`).
   - Hindari `AFTER <nama_kolom>` agar tidak gagal bila urutan kolom di VPS berbeda.
4. **Fail-fast default**: jika suatu file migrasi gagal dieksekusi saat startup, server akan berhenti (`log.Fatalf`) supaya kegagalan langsung terlihat di log container. Set `MIGRATION_FAIL_FAST=false` hanya jika terpaksa ingin melewati error saat debugging.
