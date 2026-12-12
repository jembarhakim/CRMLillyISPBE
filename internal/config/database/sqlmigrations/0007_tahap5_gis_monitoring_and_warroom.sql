-- Tahap 5: Topologi GIS, ODP Capacity, Jalur FO, Redaman Optik ONU & Insiden Massal

CREATE TABLE IF NOT EXISTS `network_topology_nodes` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `parent_id` VARCHAR(191) NULL,
    `node_type` VARCHAR(32) NOT NULL,
    `name` VARCHAR(191) NOT NULL,
    `code` VARCHAR(100) NOT NULL,
    `area_id` VARCHAR(191) NULL,
    `latitude` DOUBLE NULL,
    `longitude` DOUBLE NULL,
    `ip_address` VARCHAR(64) NULL,
    `total_ports` INT NOT NULL DEFAULT 0,
    `used_ports` INT NOT NULL DEFAULT 0,
    `damaged_ports` INT NOT NULL DEFAULT 0,
    `status` VARCHAR(32) NOT NULL DEFAULT 'active',
    `notes` TEXT NULL,
    `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY `uniq_topology_code` (`code`),
    KEY `idx_topology_parent` (`parent_id`),
    KEY `idx_topology_type` (`node_type`),
    KEY `idx_topology_area` (`area_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `network_links` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `name` VARCHAR(191) NOT NULL,
    `link_type` VARCHAR(32) NOT NULL DEFAULT 'distribution',
    `from_node_id` VARCHAR(191) NULL,
    `to_node_id` VARCHAR(191) NULL,
    `core_count` INT NOT NULL DEFAULT 12,
    `length_meters` DOUBLE NOT NULL DEFAULT 0,
    `color` VARCHAR(32) NOT NULL DEFAULT '#2563eb',
    `coordinates_json` LONGTEXT NOT NULL,
    `status` VARCHAR(32) NOT NULL DEFAULT 'active',
    `notes` TEXT NULL,
    `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY `idx_network_links_from` (`from_node_id`),
    KEY `idx_network_links_to` (`to_node_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `onu_readings` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `customer_id` VARCHAR(191) NOT NULL,
    `service_id` VARCHAR(191) NULL,
    `node_id` VARCHAR(191) NULL,
    `serial_number` VARCHAR(100) NULL,
    `rx_power_dbm` DOUBLE NOT NULL,
    `tx_power_dbm` DOUBLE NULL,
    `temperature_c` DOUBLE NULL,
    `voltage_v` DOUBLE NULL,
    `status` VARCHAR(32) NOT NULL DEFAULT 'normal',
    `source` VARCHAR(32) NOT NULL DEFAULT 'manual',
    `notes` TEXT NULL,
    `recorded_at` DATETIME(3) NOT NULL,
    `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
    KEY `idx_onu_customer_time` (`customer_id`, `recorded_at`),
    KEY `idx_onu_status` (`status`),
    KEY `idx_onu_node` (`node_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `optical_alert_rules` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `name` VARCHAR(191) NOT NULL,
    `warning_threshold_dbm` DOUBLE NOT NULL DEFAULT -25,
    `critical_threshold_dbm` DOUBLE NOT NULL DEFAULT -28,
    `cooldown_minutes` INT NOT NULL DEFAULT 120,
    `notify_phone` VARCHAR(64) NULL,
    `notify_telegram` TINYINT(1) NOT NULL DEFAULT 1,
    `is_active` TINYINT(1) NOT NULL DEFAULT 1,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO `optical_alert_rules` (`id`, `name`, `warning_threshold_dbm`, `critical_threshold_dbm`, `cooldown_minutes`, `notify_telegram`, `is_active`)
VALUES ('default-optical-rule', 'Standar Redaman Optik FTTH', -25.0, -28.0, 120, 1, 1);

CREATE TABLE IF NOT EXISTS `optical_alert_logs` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `customer_id` VARCHAR(191) NOT NULL,
    `reading_id` VARCHAR(191) NOT NULL,
    `rx_power_dbm` DOUBLE NOT NULL,
    `severity` VARCHAR(32) NOT NULL,
    `channel` VARCHAR(32) NOT NULL,
    `sent_at` DATETIME(3) NOT NULL,
    KEY `idx_optical_alert_customer_time` (`customer_id`, `sent_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `mass_incidents` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `title` VARCHAR(255) NOT NULL,
    `root_node_id` VARCHAR(191) NULL,
    `area_id` VARCHAR(191) NULL,
    `map_name` VARCHAR(191) NULL,
    `status` VARCHAR(32) NOT NULL DEFAULT 'active',
    `severity` VARCHAR(32) NOT NULL DEFAULT 'major',
    `affected_count` INT NOT NULL DEFAULT 0,
    `master_ticket_id` BIGINT UNSIGNED NULL,
    `eta_at` DATETIME(3) NULL,
    `public_message` TEXT NULL,
    `center_lat` DOUBLE NULL,
    `center_lng` DOUBLE NULL,
    `radius_meters` INT NOT NULL DEFAULT 350,
    `broadcast_sent_at` DATETIME(3) NULL,
    `detected_at` DATETIME(3) NOT NULL,
    `resolved_at` DATETIME(3) NULL,
    `auto_detected` TINYINT(1) NOT NULL DEFAULT 0,
    `created_by` VARCHAR(191) NULL,
    `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY `idx_mass_incidents_status` (`status`),
    KEY `idx_mass_incidents_area` (`area_id`),
    KEY `idx_mass_incidents_map` (`map_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `mass_incident_affected` (
    `id` VARCHAR(191) NOT NULL PRIMARY KEY,
    `incident_id` VARCHAR(191) NOT NULL,
    `customer_id` VARCHAR(191) NULL,
    `device_ip` VARCHAR(64) NULL,
    `device_name` VARCHAR(191) NULL,
    `status` VARCHAR(32) NOT NULL DEFAULT 'down',
    `detected_at` DATETIME(3) NOT NULL,
    `recovered_at` DATETIME(3) NULL,
    KEY `idx_mia_incident` (`incident_id`),
    KEY `idx_mia_customer` (`customer_id`),
    KEY `idx_mia_ip` (`device_ip`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET @has_odp_node_id := (
    SELECT COUNT(*)
    FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE()
      AND TABLE_NAME = 'customer_services'
      AND COLUMN_NAME = 'odp_node_id'
);
SET @sql_add_odp_node_id := IF(
    @has_odp_node_id = 0,
    'ALTER TABLE `customer_services` ADD COLUMN `odp_node_id` VARCHAR(191) NULL AFTER `router_id`, ADD INDEX `idx_customer_services_odp_node_id` (`odp_node_id`)',
    'SELECT 1'
);
PREPARE stmt_odp_node_id FROM @sql_add_odp_node_id;
EXECUTE stmt_odp_node_id;
DEALLOCATE PREPARE stmt_odp_node_id;
