-- Migration 0002: Tahap 2 Quick Wins Schema Verification
-- Ensures field_payment, service_requests, isolation logs, multi-location inventory columns,
-- and nullable invoices.customer_id for B2B milestone invoicing exist on MySQL 5.7/8.0 and MariaDB.

-- 1. invoice_payments table (PAY-03 & PAY-09)
CREATE TABLE IF NOT EXISTS `invoice_payments` (
    `id` VARCHAR(191) NOT NULL,
    `invoice_id` VARCHAR(191) NOT NULL,
    `amount` BIGINT NOT NULL,
    `payment_type` VARCHAR(50) NOT NULL,
    `method` VARCHAR(50) NOT NULL,
    `receipt_path` VARCHAR(500) NOT NULL,
    `reason` TEXT NULL,
    `collected_by` VARCHAR(191) NOT NULL,
    `closing_id` VARCHAR(191) NULL,
    `transaction_id` VARCHAR(191) NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_invoice_payments_invoice_id` (`invoice_id`),
    INDEX `idx_invoice_payments_payment_type` (`payment_type`),
    INDEX `idx_invoice_payments_collected_by` (`collected_by`),
    INDEX `idx_invoice_payments_closing_id` (`closing_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 2. field_payment_closings table (PAY-09)
CREATE TABLE IF NOT EXISTS `field_payment_closings` (
    `id` VARCHAR(191) NOT NULL,
    `collector_id` VARCHAR(191) NOT NULL,
    `account_id` VARCHAR(191) NOT NULL,
    `verified_by` VARCHAR(191) NOT NULL,
    `total` BIGINT NOT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_field_payment_closings_collector_id` (`collector_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 3. customer_isolation_logs table (PAY-07)
CREATE TABLE IF NOT EXISTS `customer_isolation_logs` (
    `id` VARCHAR(191) NOT NULL,
    `customer_id` VARCHAR(191) NOT NULL,
    `action` VARCHAR(20) NOT NULL,
    `reason` TEXT NOT NULL,
    `mac_addresses` TEXT NOT NULL,
    `result` TEXT NOT NULL,
    `performed_by` VARCHAR(191) NOT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_customer_isolation_logs_customer_id` (`customer_id`),
    INDEX `idx_customer_isolation_logs_performed_by` (`performed_by`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 4. customer_service_requests table (POR-04)
CREATE TABLE IF NOT EXISTS `customer_service_requests` (
    `id` VARCHAR(191) NOT NULL,
    `customer_id` VARCHAR(191) NOT NULL,
    `request_type` VARCHAR(30) NOT NULL,
    `status` VARCHAR(30) NOT NULL DEFAULT 'pending',
    `current_product_id` VARCHAR(191) NULL,
    `requested_product_id` VARCHAR(191) NULL,
    `new_address` TEXT NULL,
    `new_latitude` DOUBLE NULL,
    `new_longitude` DOUBLE NULL,
    `new_area_id` VARCHAR(191) NULL,
    `note` TEXT NULL,
    `attachment_url` VARCHAR(255) NULL,
    `reviewed_by` VARCHAR(191) NULL,
    `reviewed_at` DATETIME(3) NULL,
    `review_note` TEXT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_svc_req_customer` (`customer_id`),
    INDEX `idx_svc_req_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 5. Multi-location inventory columns on itemskeluar (INV-02)
SET @has_itemskeluar := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemskeluar'
);
SET @has_ik_holder := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemskeluar' AND COLUMN_NAME = 'holder_id'
);
SET @stmt_ik_holder := IF(
    @has_itemskeluar > 0 AND @has_ik_holder = 0,
    'ALTER TABLE `itemskeluar` ADD COLUMN `holder_id` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_ik_holder FROM @stmt_ik_holder;
EXECUTE p_ik_holder;
DEALLOCATE PREPARE p_ik_holder;

SET @has_ik_tref := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemskeluar' AND COLUMN_NAME = 'transfer_ref'
);
SET @stmt_ik_tref := IF(
    @has_itemskeluar > 0 AND @has_ik_tref = 0,
    'ALTER TABLE `itemskeluar` ADD COLUMN `transfer_ref` CHAR(32) NULL',
    'SELECT 1'
);
PREPARE p_ik_tref FROM @stmt_ik_tref;
EXECUTE p_ik_tref;
DEALLOCATE PREPARE p_ik_tref;

SET @has_ik_cby := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemskeluar' AND COLUMN_NAME = 'created_by'
);
SET @stmt_ik_cby := IF(
    @has_itemskeluar > 0 AND @has_ik_cby = 0,
    'ALTER TABLE `itemskeluar` ADD COLUMN `created_by` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_ik_cby FROM @stmt_ik_cby;
EXECUTE p_ik_cby;
DEALLOCATE PREPARE p_ik_cby;

-- 6. Multi-location inventory columns on itemsmasuk (INV-02)
SET @has_itemsmasuk := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemsmasuk'
);
SET @has_im_holder := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemsmasuk' AND COLUMN_NAME = 'holder_id'
);
SET @stmt_im_holder := IF(
    @has_itemsmasuk > 0 AND @has_im_holder = 0,
    'ALTER TABLE `itemsmasuk` ADD COLUMN `holder_id` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_im_holder FROM @stmt_im_holder;
EXECUTE p_im_holder;
DEALLOCATE PREPARE p_im_holder;

SET @has_im_tref := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemsmasuk' AND COLUMN_NAME = 'transfer_ref'
);
SET @stmt_im_tref := IF(
    @has_itemsmasuk > 0 AND @has_im_tref = 0,
    'ALTER TABLE `itemsmasuk` ADD COLUMN `transfer_ref` CHAR(32) NULL',
    'SELECT 1'
);
PREPARE p_im_tref FROM @stmt_im_tref;
EXECUTE p_im_tref;
DEALLOCATE PREPARE p_im_tref;

SET @has_im_cby := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'itemsmasuk' AND COLUMN_NAME = 'created_by'
);
SET @stmt_im_cby := IF(
    @has_itemsmasuk > 0 AND @has_im_cby = 0,
    'ALTER TABLE `itemsmasuk` ADD COLUMN `created_by` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_im_cby FROM @stmt_im_cby;
EXECUTE p_im_cby;
DEALLOCATE PREPARE p_im_cby;

-- 7. Allow nullable invoices.customer_id so pure B2B milestones can issue real CRM invoices (PRJ-03)
SET @has_invoices := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices'
);
SET @inv_cust_nullable := (
    SELECT IS_NULLABLE FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'invoices' AND COLUMN_NAME = 'customer_id'
    LIMIT 1
);
SET @stmt_inv_cust_null := IF(
    @has_invoices > 0 AND @inv_cust_nullable = 'NO',
    'ALTER TABLE `invoices` MODIFY COLUMN `customer_id` VARCHAR(191) NULL',
    'SELECT 1'
);
PREPARE p_inv_cust_null FROM @stmt_inv_cust_null;
EXECUTE p_inv_cust_null;
DEALLOCATE PREPARE p_inv_cust_null;
