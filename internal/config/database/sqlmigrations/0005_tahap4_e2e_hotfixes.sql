-- Migration 0005: E2E Hotfixes (customer_services nullable legacy columns)
-- Idempotent for MySQL 5.7/8.0 and MariaDB.

SET @has_cs := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services');

SET @cs_ct_notnull := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services'
      AND COLUMN_NAME = 'cable_type' AND IS_NULLABLE = 'NO'
);
SET @s_cs_1 := IF(@has_cs > 0 AND @cs_ct_notnull > 0,
    'ALTER TABLE `customer_services` MODIFY COLUMN `cable_type` VARCHAR(100) NULL DEFAULT NULL',
    'SELECT 1');
PREPARE p_cs_1 FROM @s_cs_1; EXECUTE p_cs_1; DEALLOCATE PREPARE p_cs_1;

SET @cs_cl_notnull := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services'
      AND COLUMN_NAME = 'cable_length' AND IS_NULLABLE = 'NO'
);
SET @s_cs_2 := IF(@has_cs > 0 AND @cs_cl_notnull > 0,
    'ALTER TABLE `customer_services` MODIFY COLUMN `cable_length` DECIMAL(10,2) NULL DEFAULT NULL',
    'SELECT 1');
PREPARE p_cs_2 FROM @s_cs_2; EXECUTE p_cs_2; DEALLOCATE PREPARE p_cs_2;

SET @cs_ep_notnull := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer_services'
      AND COLUMN_NAME = 'end_port_type' AND IS_NULLABLE = 'NO'
);
SET @s_cs_3 := IF(@has_cs > 0 AND @cs_ep_notnull > 0,
    'ALTER TABLE `customer_services` MODIFY COLUMN `end_port_type` VARCHAR(50) NULL DEFAULT NULL',
    'SELECT 1');
PREPARE p_cs_3 FROM @s_cs_3; EXECUTE p_cs_3; DEALLOCATE PREPARE p_cs_3;
