-- Migration 0003: Tahap 3 Foundation, Multi-Service, Network Adapter & Monitoring Logs
-- Idempotent for MySQL 5.7/8.0 and MariaDB.

-- 1. Encrypted Router / RADIUS credentials (NET-01)
CREATE TABLE IF NOT EXISTS `router_credentials` (
    `id` VARCHAR(191) NOT NULL,
    `name` VARCHAR(191) NOT NULL,
    `vendor` VARCHAR(32) NOT NULL DEFAULT 'mikrotik',
    `host` VARCHAR(191) NOT NULL,
    `port` INT NOT NULL DEFAULT 8728,
    `username` VARCHAR(191) NOT NULL,
    `encrypted_password` TEXT NOT NULL,
    `use_tls` BOOLEAN NOT NULL DEFAULT FALSE,
    `is_default` BOOLEAN NOT NULL DEFAULT FALSE,
    `is_active` BOOLEAN NOT NULL DEFAULT TRUE,
    `notes` TEXT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_router_cred_vendor` (`vendor`),
    INDEX `idx_router_cred_default` (`is_default`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 2. Historical device status transition logs (NET-04)
CREATE TABLE IF NOT EXISTS `device_status_logs` (
    `id` VARCHAR(191) NOT NULL,
    `device_id` VARCHAR(191) NULL,
    `device_name` VARCHAR(191) NOT NULL,
    `ip_address` VARCHAR(64) NOT NULL,
    `previous_status` VARCHAR(32) NULL,
    `new_status` VARCHAR(32) NOT NULL,
    `source` VARCHAR(32) NOT NULL,
    `alert_sent` BOOLEAN NOT NULL DEFAULT FALSE,
    `recorded_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_dev_status_log_dev` (`device_id`),
    INDEX `idx_dev_status_log_ip` (`ip_address`),
    INDEX `idx_dev_status_log_at` (`recorded_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 3. Standalone background worker execution logs (FND-03)
CREATE TABLE IF NOT EXISTS `background_job_logs` (
    `id` VARCHAR(191) NOT NULL,
    `job_name` VARCHAR(100) NOT NULL,
    `status` VARCHAR(24) NOT NULL,
    `attempts` INT NOT NULL DEFAULT 1,
    `duration_ms` BIGINT NOT NULL DEFAULT 0,
    `summary` TEXT NULL,
    `error_message` TEXT NULL,
    `started_at` DATETIME(3) NOT NULL,
    `finished_at` DATETIME(3) NOT NULL,
    PRIMARY KEY (`id`),
    INDEX `idx_bg_job_name` (`job_name`),
    INDEX `idx_bg_job_status` (`status`),
    INDEX `idx_bg_job_finished` (`finished_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 4. Multi-service relational columns on customer_services (FND-04)
SET @has_cs := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services'
);

SET @has_cs_product := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'product_id'
);
SET @stmt_cs_product := IF(@has_cs > 0 AND @has_cs_product = 0, 'ALTER TABLE `customer_services` ADD COLUMN `product_id` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_cs_product FROM @stmt_cs_product; EXECUTE p_cs_product; DEALLOCATE PREPARE p_cs_product;

SET @has_cs_router := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'router_id'
);
SET @stmt_cs_router := IF(@has_cs > 0 AND @has_cs_router = 0, 'ALTER TABLE `customer_services` ADD COLUMN `router_id` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_cs_router FROM @stmt_cs_router; EXECUTE p_cs_router; DEALLOCATE PREPARE p_cs_router;

SET @has_cs_odp := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'odp_code'
);
SET @stmt_cs_odp := IF(@has_cs > 0 AND @has_cs_odp = 0, 'ALTER TABLE `customer_services` ADD COLUMN `odp_code` VARCHAR(100) NULL', 'SELECT 1');
PREPARE p_cs_odp FROM @stmt_cs_odp; EXECUTE p_cs_odp; DEALLOCATE PREPARE p_cs_odp;

SET @has_cs_label := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'service_label'
);
SET @stmt_cs_label := IF(@has_cs > 0 AND @has_cs_label = 0, 'ALTER TABLE `customer_services` ADD COLUMN `service_label` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_cs_label FROM @stmt_cs_label; EXECUTE p_cs_label; DEALLOCATE PREPARE p_cs_label;

SET @has_cs_ip := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'ip_address'
);
SET @stmt_cs_ip := IF(@has_cs > 0 AND @has_cs_ip = 0, 'ALTER TABLE `customer_services` ADD COLUMN `ip_address` VARCHAR(64) NULL', 'SELECT 1');
PREPARE p_cs_ip FROM @stmt_cs_ip; EXECUTE p_cs_ip; DEALLOCATE PREPARE p_cs_ip;

SET @has_cs_mac := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND COLUMN_NAME = 'mac_address'
);
SET @stmt_cs_mac := IF(@has_cs > 0 AND @has_cs_mac = 0, 'ALTER TABLE `customer_services` ADD COLUMN `mac_address` VARCHAR(64) NULL', 'SELECT 1');
PREPARE p_cs_mac FROM @stmt_cs_mac; EXECUTE p_cs_mac; DEALLOCATE PREPARE p_cs_mac;

SET @has_cs_prod_idx := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services' AND INDEX_NAME = 'idx_customer_services_product_id'
);
SET @stmt_cs_prod_idx := IF(@has_cs > 0 AND @has_cs_prod_idx = 0, 'CREATE INDEX `idx_customer_services_product_id` ON `customer_services` (`product_id`)', 'SELECT 1');
PREPARE p_cs_prod_idx FROM @stmt_cs_prod_idx; EXECUTE p_cs_prod_idx; DEALLOCATE PREPARE p_cs_prod_idx;

-- Backfill product_id, ip_address, and mac_address from linked network_devices safely
SET @has_nd := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'network_devices'
);
SET @stmt_backfill_cs := IF(
    @has_cs > 0 AND @has_nd > 0,
    'UPDATE `customer_services` cs JOIN `network_devices` nd ON cs.`device_id` COLLATE utf8mb4_unicode_ci = nd.`id` COLLATE utf8mb4_unicode_ci SET cs.`product_id` = COALESCE(cs.`product_id`, nd.`product_id`), cs.`ip_address` = COALESCE(cs.`ip_address`, nd.`ip_static`), cs.`mac_address` = COALESCE(cs.`mac_address`, nd.`mac_address`) WHERE cs.`device_id` IS NOT NULL',
    'SELECT 1'
);
PREPARE p_backfill_cs FROM @stmt_backfill_cs; EXECUTE p_backfill_cs; DEALLOCATE PREPARE p_backfill_cs;
