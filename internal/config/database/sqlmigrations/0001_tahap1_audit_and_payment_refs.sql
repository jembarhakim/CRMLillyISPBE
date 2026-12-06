-- Migration 0001: Tahap 1 Audit Log & Payment Reference Hardening
-- Idempotent for MySQL 5.7 / 8.0 and MariaDB.

-- 1. Immutable audit_logs table
CREATE TABLE IF NOT EXISTS `audit_logs` (
    `id` VARCHAR(191) NOT NULL,
    `user_id` VARCHAR(191) NULL,
    `actor_name` VARCHAR(191) NULL,
    `actor_role` VARCHAR(64) NULL,
    `action` VARCHAR(32) NOT NULL,
    `entity` VARCHAR(64) NOT NULL,
    `record_id` VARCHAR(191) NOT NULL,
    `old_value` LONGTEXT NULL,
    `new_value` LONGTEXT NULL,
    `ip_address` VARCHAR(64) NULL,
    `metadata` TEXT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_audit_logs_user_id` (`user_id`),
    INDEX `idx_audit_logs_action` (`action`),
    INDEX `idx_audit_logs_entity` (`entity`),
    INDEX `idx_audit_logs_record_id` (`record_id`),
    INDEX `idx_audit_logs_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 2. Add invoices.paid_at column if missing
SET @has_invoices_table := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices'
);
SET @has_paid_at := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices' AND COLUMN_NAME = 'paid_at'
);
SET @stmt_paid_at := IF(
    @has_invoices_table > 0 AND @has_paid_at = 0,
    'ALTER TABLE `invoices` ADD COLUMN `paid_at` DATETIME(3) NULL',
    'SELECT 1'
);
PREPARE p_paid_at FROM @stmt_paid_at;
EXECUTE p_paid_at;
DEALLOCATE PREPARE p_paid_at;

-- 3. Add invoices.project_id column and index if missing
SET @has_project_id := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices' AND COLUMN_NAME = 'project_id'
);
SET @stmt_project_id := IF(
    @has_invoices_table > 0 AND @has_project_id = 0,
    'ALTER TABLE `invoices` ADD COLUMN `project_id` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_project_id FROM @stmt_project_id;
EXECUTE p_project_id;
DEALLOCATE PREPARE p_project_id;

SET @has_idx_invoices_project := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices' AND INDEX_NAME = 'idx_invoices_project'
);
SET @stmt_idx_invoices_project := IF(
    @has_invoices_table > 0 AND @has_idx_invoices_project = 0,
    'CREATE INDEX `idx_invoices_project` ON `invoices` (`project_id`)',
    'SELECT 1'
);
PREPARE p_idx_invoices_project FROM @stmt_idx_invoices_project;
EXECUTE p_idx_invoices_project;
DEALLOCATE PREPARE p_idx_invoices_project;

-- 4. Add transactions.external_ref column and unique index if missing
SET @has_transactions_table := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'transactions'
);
SET @has_external_ref := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'transactions' AND COLUMN_NAME = 'external_ref'
);
SET @stmt_external_ref := IF(
    @has_transactions_table > 0 AND @has_external_ref = 0,
    'ALTER TABLE `transactions` ADD COLUMN `external_ref` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_external_ref FROM @stmt_external_ref;
EXECUTE p_external_ref;
DEALLOCATE PREPARE p_external_ref;

SET @has_idx_external_ref := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'transactions' AND INDEX_NAME = 'idx_transactions_external_ref'
);
SET @stmt_idx_external_ref := IF(
    @has_transactions_table > 0 AND @has_idx_external_ref = 0,
    'CREATE UNIQUE INDEX `idx_transactions_external_ref` ON `transactions` (`external_ref`)',
    'SELECT 1'
);
PREPARE p_idx_external_ref FROM @stmt_idx_external_ref;
EXECUTE p_idx_external_ref;
DEALLOCATE PREPARE p_idx_external_ref;
