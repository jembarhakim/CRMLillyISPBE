-- Migration 0006: Deep E2E Hotfixes (customer.must_change_password)
-- Idempotent for MySQL 5.7/8.0 and MariaDB.

SET @has_cust := (SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer');

SET @has_cust_mcp := (
    SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'customer' AND COLUMN_NAME = 'must_change_password'
);
SET @s_cust_1 := IF(@has_cust > 0 AND @has_cust_mcp = 0,
    'ALTER TABLE `customer` ADD COLUMN `must_change_password` TINYINT(1) NOT NULL DEFAULT 0',
    'SELECT 1');
PREPARE p_cust_1 FROM @s_cust_1; EXECUTE p_cust_1; DEALLOCATE PREPARE p_cust_1;
