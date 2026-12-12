-- Tahap 6: Backlog Lanjutan (Denda Keterlambatan, Bandwidth MRTG, FAQ Chatbot, Alert Stok Minimum)

CREATE TABLE IF NOT EXISTS `late_fee_configs` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `fee_type` VARCHAR(32) NOT NULL DEFAULT 'fixed',
    `fee_value` DOUBLE NOT NULL DEFAULT 10000,
    `grace_days` INT NOT NULL DEFAULT 3,
    `max_fee` DOUBLE NOT NULL DEFAULT 50000,
    `per_day` TINYINT(1) NOT NULL DEFAULT 0,
    `is_active` TINYINT(1) NOT NULL DEFAULT 0,
    `updated_by` VARCHAR(191) NULL,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO `late_fee_configs` (`id`, `fee_type`, `fee_value`, `grace_days`, `max_fee`, `per_day`, `is_active`)
VALUES ('default-late-fee', 'fixed', 10000, 3, 50000, 0, 0);

CREATE TABLE IF NOT EXISTS `invoice_late_fee_logs` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `invoice_id` VARCHAR(191) NOT NULL,
    `customer_id` VARCHAR(191) NOT NULL,
    `fee_date` VARCHAR(10) NOT NULL,
    `days_late` INT NOT NULL DEFAULT 0,
    `fee_amount` DOUBLE NOT NULL,
    `invoice_item_id` VARCHAR(191) NULL,
    `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY `uniq_late_fee_invoice_date` (`invoice_id`, `fee_date`),
    KEY `idx_late_fee_customer` (`customer_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `bandwidth_samples` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `customer_id` VARCHAR(191) NOT NULL,
    `service_id` VARCHAR(191) NULL,
    `interface_name` VARCHAR(128) NULL,
    `rx_bps` BIGINT NOT NULL DEFAULT 0,
    `tx_bps` BIGINT NOT NULL DEFAULT 0,
    `source` VARCHAR(32) NOT NULL DEFAULT 'manual',
    `recorded_at` DATETIME(3) NOT NULL,
    KEY `idx_bw_customer_recorded` (`customer_id`, `recorded_at`),
    KEY `idx_bw_recorded_at` (`recorded_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `faq_articles` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `category` VARCHAR(64) NOT NULL,
    `title` VARCHAR(255) NOT NULL,
    `content` TEXT NOT NULL,
    `keywords` VARCHAR(512) NOT NULL DEFAULT '',
    `troubleshooting_steps` LONGTEXT NULL,
    `sort_order` INT NOT NULL DEFAULT 0,
    `is_active` TINYINT(1) NOT NULL DEFAULT 1,
    `helpful_count` INT NOT NULL DEFAULT 0,
    `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY `idx_faq_category` (`category`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO `faq_articles` (`id`, `category`, `title`, `content`, `keywords`, `troubleshooting_steps`, `sort_order`, `is_active`) VALUES
('faq-los-merah', 'Koneksi', 'Lampu LOS Merah Berkedip / Internet Mati Total', 'Lampu LOS merah menandakan kabel fiber optik terputus atau redaman sinyal sangat lemah sebelum masuk ke modem ONT.', 'los,merah,mati,offline,putus,kabel,redaman,ont', '["Periksa kabel patchcord kuning dari roset dinding ke modem agar terpasang rapat dan tidak tertekuk tajam.","Matikan modem selama 30 detik lalu nyalakan kembali.","Jika lampu LOS tetap berkedip merah, lanjut buat tiket agar teknisi memeriksa jalur FO / ODP."]', 1, 1),
('faq-wifi-lemot', 'Koneksi', 'Koneksi WiFi Terasa Lambat / Putus-Putus', 'Kecepatan lambat biasanya disebabkan interferensi sinyal WiFi, terlalu banyak perangkat terhubung, atau pembatasan FUP/paket.', 'lemot,lambat,buffering,lag,wifi,putus,sinyal', '["Restart modem/router Anda (cabut adaptor 15 detik lalu pasang kembali).","Uji kecepatan dengan posisi dekat router dan matikan sementara unduhan berat di perangkat lain.","Pastikan perangkat terhubung ke jaringan 5GHz bila tersedia untuk kestabilan lebih baik."]', 2, 1),
('faq-tidak-bisa-browsing', 'Koneksi', 'WiFi Terhubung Tetapi Tidak Bisa Membuka Website', 'Perangkat mendapat sinyal WiFi tetapi tidak bisa browsing bisa terjadi karena tagihan terisolir, DNS, atau gangguan area.', 'terhubung,connected,no internet,browsing,isolir,dns', '["Periksa status tagihan di tab Tagihan untuk memastikan layanan tidak sedang terisolir.","Cek apakah ada banner pengumuman gangguan massal di atas halaman portal.","Restart modem dan coba buka kembali setelah 2 menit."]', 3, 1),
('faq-cara-bayar-tagihan', 'Pembayaran', 'Cara Membayar Tagihan Bulanan & Aktivasi Otomatis', 'Pembayaran dapat dilakukan melalui Virtual Account Bank, QRIS, atau pembayaran tunai melalui kolektor lapangan.', 'bayar,tagihan,invoice,va,qris,isolir,konfirmasi', '["Buka tab Tagihan pada Portal Pelanggan ini.","Pilih tagihan belum lunas lalu klik tombol Bayar Sekarang untuk mendapatkan kode VA/QRIS.","Setelah pembayaran sukses terverifikasi otomatis, layanan yang terisolir akan aktif kembali dalam 1-5 menit."]', 4, 1),
('faq-restart-modem', 'Perangkat', 'Panduan Restart & Ganti Password WiFi Modem', 'Merestart modem secara berkala membantu menyegarkan koneksi PPPOE/IPoE dan membebaskan memori router.', 'restart,reboot,password,wifi,ganti,modem,router', '["Matikan tombol power modem selama 30 detik lalu nyalakan lagi dan tunggu lampu PON hijau stabil.","Jangan menekan tombol Reset kecil di belakang modem karena dapat menghapus konfigurasi PPPoE ISP.","Untuk mengganti password WiFi, hubungi CS atau ajukan permintaan melalui tiket."]', 5, 1);

CREATE TABLE IF NOT EXISTS `low_stock_alert_logs` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `item_id` VARCHAR(191) NOT NULL,
    `alert_date` VARCHAR(10) NOT NULL,
    `current_stock` INT NOT NULL,
    `minimum_stock` INT NOT NULL,
    `sent_at` DATETIME(3) NOT NULL,
    UNIQUE KEY `uniq_low_stock_item_date` (`item_id`, `alert_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @has_exempt_late_fee := (
    SELECT COUNT(*)
    FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'customer'
      AND COLUMN_NAME = 'exempt_late_fee'
);
SET @sql_add_exempt_late_fee := IF(
    @has_exempt_late_fee = 0,
    'ALTER TABLE `customer` ADD COLUMN `exempt_late_fee` TINYINT(1) NOT NULL DEFAULT 0 AFTER `is_collaborator`',
    'SELECT 1'
);
PREPARE stmt_exempt_late_fee FROM @sql_add_exempt_late_fee;
EXECUTE stmt_exempt_late_fee;
DEALLOCATE PREPARE stmt_exempt_late_fee;
