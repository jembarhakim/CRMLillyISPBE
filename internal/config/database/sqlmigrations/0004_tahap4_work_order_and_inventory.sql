-- Migration 0004: Tahap 4 Work Order Workflow, Verification, SLA, Signature & Inventory Integration
-- Idempotent for MySQL 5.7/8.0 and MariaDB.

-- 1. Work order status transition logs with GPS (WO-05)
CREATE TABLE IF NOT EXISTS `work_order_status_logs` (
    `id` VARCHAR(191) NOT NULL,
    `ticket_id` BIGINT UNSIGNED NOT NULL,
    `from_status` VARCHAR(32) NOT NULL,
    `to_status` VARCHAR(32) NOT NULL,
    `changed_by` VARCHAR(191) NOT NULL,
    `reason` TEXT NULL,
    `latitude` DOUBLE NULL,
    `longitude` DOUBLE NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_wo_status_logs_ticket` (`ticket_id`),
    INDEX `idx_wo_status_logs_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 2. Work order assignment / reassignment / rejection logs (WO-03)
CREATE TABLE IF NOT EXISTS `work_order_assignment_logs` (
    `id` VARCHAR(191) NOT NULL,
    `ticket_id` BIGINT UNSIGNED NOT NULL,
    `action` VARCHAR(24) NOT NULL,
    `from_technician_id` VARCHAR(191) NULL,
    `to_technician_id` VARCHAR(191) NULL,
    `actor_id` VARCHAR(191) NOT NULL,
    `reason` TEXT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_wo_assign_logs_ticket` (`ticket_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 3. SLA target configuration per ticket classification & priority (WO-11)
CREATE TABLE IF NOT EXISTS `work_order_sla_configs` (
    `id` VARCHAR(191) NOT NULL,
    `classification_id` VARCHAR(24) NOT NULL,
    `priority` VARCHAR(24) NOT NULL DEFAULT 'normal',
    `target_hours` INT NOT NULL DEFAULT 24,
    `escalate_before_minutes` INT NOT NULL DEFAULT 60,
    `is_active` BOOLEAN NOT NULL DEFAULT TRUE,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_wo_sla_class_prio` (`classification_id`, `priority`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO `work_order_sla_configs` (`id`, `classification_id`, `priority`, `target_hours`, `escalate_before_minutes`, `is_active`) VALUES
('sla-gangguan-critical', 'gangguan', 'critical', 4, 30, TRUE),
('sla-gangguan-high', 'gangguan', 'high', 8, 60, TRUE),
('sla-gangguan-normal', 'gangguan', 'normal', 24, 60, TRUE),
('sla-psb-normal', 'psb', 'normal', 48, 120, TRUE),
('sla-dismantle-normal', 'dismantle', 'normal', 72, 120, TRUE),
('sla-lainnya-normal', 'lainnya', 'normal', 48, 120, TRUE);

-- 4. Consumable material deduction linkage for PSB & WO tickets (INV-03)
CREATE TABLE IF NOT EXISTS `work_order_material_usages` (
    `id` VARCHAR(191) NOT NULL,
    `ticket_id` BIGINT UNSIGNED NULL,
    `installation_id` VARCHAR(191) NULL,
    `items_keluar_id` VARCHAR(64) NULL,
    `item_id` VARCHAR(191) NOT NULL,
    `qty` INT NOT NULL,
    `unit` VARCHAR(24) NOT NULL DEFAULT 'PCS',
    `notes` TEXT NULL,
    `recorded_by` VARCHAR(191) NOT NULL,
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (`id`),
    INDEX `idx_wo_mat_ticket` (`ticket_id`),
    INDEX `idx_wo_mat_inst` (`installation_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- 5. Additive columns on trouble_tickets
SET @has_tt := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets');

SET @has_tt_wo_stage := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'wo_stage');
SET @s_tt_1 := IF(@has_tt > 0 AND @has_tt_wo_stage = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `wo_stage` VARCHAR(32) NOT NULL DEFAULT ''open''', 'SELECT 1');
PREPARE p_tt_1 FROM @s_tt_1; EXECUTE p_tt_1; DEALLOCATE PREPARE p_tt_1;

SET @has_tt_priority := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'priority');
SET @s_tt_2 := IF(@has_tt > 0 AND @has_tt_priority = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `priority` VARCHAR(20) NOT NULL DEFAULT ''normal''', 'SELECT 1');
PREPARE p_tt_2 FROM @s_tt_2; EXECUTE p_tt_2; DEALLOCATE PREPARE p_tt_2;

SET @has_tt_sched := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'scheduled_at');
SET @s_tt_3 := IF(@has_tt > 0 AND @has_tt_sched = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `scheduled_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_tt_3 FROM @s_tt_3; EXECUTE p_tt_3; DEALLOCATE PREPARE p_tt_3;

SET @has_tt_sla_due := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'sla_due_at');
SET @s_tt_4 := IF(@has_tt > 0 AND @has_tt_sla_due = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `sla_due_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_tt_4 FROM @s_tt_4; EXECUTE p_tt_4; DEALLOCATE PREPARE p_tt_4;

SET @has_tt_sla_esc := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'sla_escalated_at');
SET @s_tt_5 := IF(@has_tt > 0 AND @has_tt_sla_esc = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `sla_escalated_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_tt_5 FROM @s_tt_5; EXECUTE p_tt_5; DEALLOCATE PREPARE p_tt_5;

SET @has_tt_dbm := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'optical_power_dbm');
SET @s_tt_6 := IF(@has_tt > 0 AND @has_tt_dbm = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `optical_power_dbm` DOUBLE NULL', 'SELECT 1');
PREPARE p_tt_6 FROM @s_tt_6; EXECUTE p_tt_6; DEALLOCATE PREPARE p_tt_6;

SET @has_tt_rlat := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'report_latitude');
SET @s_tt_7 := IF(@has_tt > 0 AND @has_tt_rlat = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `report_latitude` DOUBLE NULL', 'SELECT 1');
PREPARE p_tt_7 FROM @s_tt_7; EXECUTE p_tt_7; DEALLOCATE PREPARE p_tt_7;

SET @has_tt_rlng := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'report_longitude');
SET @s_tt_8 := IF(@has_tt > 0 AND @has_tt_rlng = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `report_longitude` DOUBLE NULL', 'SELECT 1');
PREPARE p_tt_8 FROM @s_tt_8; EXECUTE p_tt_8; DEALLOCATE PREPARE p_tt_8;

SET @has_tt_sig := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'customer_signature_path');
SET @s_tt_9 := IF(@has_tt > 0 AND @has_tt_sig = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `customer_signature_path` VARCHAR(255) NULL', 'SELECT 1');
PREPARE p_tt_9 FROM @s_tt_9; EXECUTE p_tt_9; DEALLOCATE PREPARE p_tt_9;

SET @has_tt_sby := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'customer_signed_by');
SET @s_tt_10 := IF(@has_tt > 0 AND @has_tt_sby = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `customer_signed_by` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_tt_10 FROM @s_tt_10; EXECUTE p_tt_10; DEALLOCATE PREPARE p_tt_10;

SET @has_tt_sat := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'customer_signed_at');
SET @s_tt_11 := IF(@has_tt > 0 AND @has_tt_sat = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `customer_signed_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_tt_11 FROM @s_tt_11; EXECUTE p_tt_11; DEALLOCATE PREPARE p_tt_11;

SET @has_tt_vcs := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'verified_by_cs');
SET @s_tt_12 := IF(@has_tt > 0 AND @has_tt_vcs = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `verified_by_cs` TINYINT(1) NOT NULL DEFAULT 0', 'SELECT 1');
PREPARE p_tt_12 FROM @s_tt_12; EXECUTE p_tt_12; DEALLOCATE PREPARE p_tt_12;

SET @has_tt_vuid := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'verified_by_user_id');
SET @s_tt_13 := IF(@has_tt > 0 AND @has_tt_vuid = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `verified_by_user_id` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_tt_13 FROM @s_tt_13; EXECUTE p_tt_13; DEALLOCATE PREPARE p_tt_13;

SET @has_tt_vat := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'verified_at');
SET @s_tt_14 := IF(@has_tt > 0 AND @has_tt_vat = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `verified_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_tt_14 FROM @s_tt_14; EXECUTE p_tt_14; DEALLOCATE PREPARE p_tt_14;

SET @has_tt_rej := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'rejection_reason');
SET @s_tt_15 := IF(@has_tt > 0 AND @has_tt_rej = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `rejection_reason` TEXT NULL', 'SELECT 1');
PREPARE p_tt_15 FROM @s_tt_15; EXECUTE p_tt_15; DEALLOCATE PREPARE p_tt_15;

SET @has_tt_lock := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'trouble_tickets' AND COLUMN_NAME = 'is_locked');
SET @s_tt_16 := IF(@has_tt > 0 AND @has_tt_lock = 0, 'ALTER TABLE `trouble_tickets` ADD COLUMN `is_locked` TINYINT(1) NOT NULL DEFAULT 0', 'SELECT 1');
PREPARE p_tt_16 FROM @s_tt_16; EXECUTE p_tt_16; DEALLOCATE PREPARE p_tt_16;

-- 6. Additive columns on customer_installations
SET @has_ci := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations');

SET @has_ci_ver := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'verification_status');
SET @s_ci_1 := IF(@has_ci > 0 AND @has_ci_ver = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `verification_status` VARCHAR(24) NOT NULL DEFAULT ''pending''', 'SELECT 1');
PREPARE p_ci_1 FROM @s_ci_1; EXECUTE p_ci_1; DEALLOCATE PREPARE p_ci_1;

SET @has_ci_vby := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'verified_by');
SET @s_ci_2 := IF(@has_ci > 0 AND @has_ci_vby = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `verified_by` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_ci_2 FROM @s_ci_2; EXECUTE p_ci_2; DEALLOCATE PREPARE p_ci_2;

SET @has_ci_vat := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'verified_at');
SET @s_ci_3 := IF(@has_ci > 0 AND @has_ci_vat = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `verified_at` DATETIME(3) NULL', 'SELECT 1');
PREPARE p_ci_3 FROM @s_ci_3; EXECUTE p_ci_3; DEALLOCATE PREPARE p_ci_3;

SET @has_ci_rej := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'rejection_reason');
SET @s_ci_4 := IF(@has_ci > 0 AND @has_ci_rej = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `rejection_reason` TEXT NULL', 'SELECT 1');
PREPARE p_ci_4 FROM @s_ci_4; EXECUTE p_ci_4; DEALLOCATE PREPARE p_ci_4;

SET @has_ci_dbm := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'optical_power_dbm');
SET @s_ci_5 := IF(@has_ci > 0 AND @has_ci_dbm = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `optical_power_dbm` DOUBLE NULL', 'SELECT 1');
PREPARE p_ci_5 FROM @s_ci_5; EXECUTE p_ci_5; DEALLOCATE PREPARE p_ci_5;

SET @has_ci_sig := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_installations' AND COLUMN_NAME = 'customer_signature_path');
SET @s_ci_6 := IF(@has_ci > 0 AND @has_ci_sig = 0, 'ALTER TABLE `customer_installations` ADD COLUMN `customer_signature_path` VARCHAR(255) NULL', 'SELECT 1');
PREPARE p_ci_6 FROM @s_ci_6; EXECUTE p_ci_6; DEALLOCATE PREPARE p_ci_6;

-- 7. Technician work area assignment column on users
SET @has_users := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users');
SET @has_user_area := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'work_area_id');
SET @s_u_1 := IF(@has_users > 0 AND @has_user_area = 0, 'ALTER TABLE `users` ADD COLUMN `work_area_id` VARCHAR(191) NULL', 'SELECT 1');
PREPARE p_u_1 FROM @s_u_1; EXECUTE p_u_1; DEALLOCATE PREPARE p_u_1;

