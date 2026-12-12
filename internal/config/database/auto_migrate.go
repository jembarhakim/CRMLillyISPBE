package database

import (
	"fmt"
	"log"
	"strings"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

func AutoMigrate() error {
	db := GetDB()
	if db == nil {
		log.Println("Database connection is nil; skipping AutoMigrate")
		return fmt.Errorf("database connection is nil")
	}

	models := []interface{}{
		// Master
		&entities.Accounts{},
		&entities.Company{},
		&entities.Role{},
		&entities.Feature{},
		&entities.RolePermission{},
		&entities.User{},
		&entities.News{},

		// Customer
		&entities.Customer{},
		&entities.CustomerInstallation{},
		&entities.CustomerService{},
		&entities.CustomerServiceRequest{},

		// Invoice
		&entities.Invoice{},
		&entities.InvoiceItems{},
		&entities.InvoicePendingReason{},
		&entities.InvoicePayment{},
		&entities.PaymentAttempt{},
		&entities.FieldPaymentClosing{},
		&entities.CustomerIsolationLog{},

		// Device
		&entities.Device{},
		&entities.NetworkDevice{},
		&entities.Cable{},

		// Ticket
		&entities.TroubleTicket{},
		&entities.TicketStep{},
		&entities.TicketStepImage{},
		&entities.TechnicianStep{},
		&entities.TicketTechnicianStep{},
		&entities.SparePart{},
		&entities.TechnicianTeamMember{},
		&entities.TicketClassification{},
		&entities.TroubleTypeRow{},
		&entities.WorkOrderStatusLog{},
		&entities.WorkOrderAssignmentLog{},
		&entities.WorkOrderSLAConfig{},
		&entities.WorkOrderMaterialUsage{},

		// Broadcast
		&entities.BroadcastHistory{},
		&entities.Notification{},
		&entities.NotificationLog{},
		&entities.NotificationTemplate{},
		&entities.NotificationPreference{},

		// Inventory
		&entities.Asset{},
		&entities.AssetItem{},
		&entities.AssetTransaction{},
		&entities.Item{},
		&entities.ItemsMasuk{},
		&entities.ItemsKeluar{},
		&entities.DetailItemsMasuk{},
		&entities.DetailItemsKeluar{},
		&entities.BarangMasuk{},
		&entities.DetailBarangMasuk{},
		&entities.TicketAssetTransaction{},

		// Recurring Invoice
		&entities.RecurringInvoice{},
		&entities.RecurringInvoiceItem{},
		&entities.RecurringInvoiceHistory{},

		// B2B Incidental Project (Sprint 6)
		&entities.B2BProject{},
		&entities.B2BProjectStatusLog{},
		&entities.B2BProjectMilestone{},
		&entities.B2BQuotation{},
		&entities.B2BQuotationItem{},
		&entities.B2BProjectExpense{},
		&entities.B2BProjectWorkOrder{},
		&entities.B2BProjectBast{},

		// Netwatch & Monitoring Logs
		&entities.NetwatchDevice{},
		&entities.NetwatchEvent{},
		&entities.NetwatchConfig{},
		&entities.DudeDeviceStatus{},
		&entities.DeviceStatusLog{},
		&entities.TicketLog{},

		// Router & Worker Infrastructure
		&entities.RouterJob{},
		&entities.RouterCredential{},
		&entities.BackgroundJobLog{},

		// Tahap 5: Topology GIS, Optical & Mass Incidents
		&entities.TopologyNode{},
		&entities.NetworkLink{},
		&entities.ONUReading{},
		&entities.OpticalAlertRule{},
		&entities.OpticalAlertLog{},
		&entities.MassIncident{},
		&entities.MassIncidentAffected{},

		// Tahap 6: Late Fee, Bandwidth MRTG, FAQ Chatbot & Low Stock Alerts
		&entities.LateFeeConfig{},
		&entities.InvoiceLateFeeLog{},
		&entities.BandwidthSample{},
		&entities.FAQArticle{},
		&entities.LowStockAlertLog{},

		// Report
		&entities.InstallationReportTechnician{},
		&entities.InstallationProvisioningLog{},
		&entities.InstallationHistory{},

		// Others
		&entities.Areas{},
		&entities.Products{},
		&entities.Log{},
		&entities.AuditLog{},
		&entities.Image{},
		&entities.Transaction{},
		&entities.Transfers{},
		&entities.ReportAssets{},
		&entities.ReportCash{},
	}

	for _, model := range models {
		if db.Migrator().HasTable(model) {
			log.Printf("Skipping schema migration for existing table: %T", model)
			continue
		}

		if err := db.Migrator().CreateTable(model); err != nil {
			log.Printf("Failed to create table for %T: %v", model, err)
		}
	}

	migrateInvoiceStatusColumn(db)

	if err := db.AutoMigrate(&entities.DudeDeviceStatus{}); err != nil {
		log.Printf("Failed to migrate The Dude device status table: %v", err)
	} else if err := db.Model(&entities.DudeDeviceStatus{}).
		Where("last_down_at IS NULL AND LOWER(status) IN ?", []string{"down", "offline"}).
		UpdateColumn("last_down_at", gorm.Expr("last_seen")).Error; err != nil {
		log.Printf("Failed to backfill last-down timestamps for The Dude devices: %v", err)
	}
	// Additive column migrations for existing tables.
	if db.Migrator().HasTable(&entities.Item{}) {
		if !db.Migrator().HasColumn(&entities.Item{}, "MinimumStock") {
			if err := db.Migrator().AddColumn(&entities.Item{}, "MinimumStock"); err != nil {
				log.Printf("Failed to add minimum_stock column to items table: %v", err)
			}
		}
	}
	if db.Migrator().HasTable(&entities.Invoice{}) {
		if !db.Migrator().HasColumn(&entities.Invoice{}, "PaidAt") {
			if err := db.Migrator().AddColumn(&entities.Invoice{}, "PaidAt"); err != nil {
				log.Printf("Failed to add paid_at column to invoices table: %v", err)
			}
		}
	}
	if db.Migrator().HasTable(&entities.Transaction{}) {
		if !db.Migrator().HasColumn(&entities.Transaction{}, "ExternalRef") {
			if err := db.Migrator().AddColumn(&entities.Transaction{}, "ExternalRef"); err != nil {
				log.Printf("Failed to add external_ref column to transactions table: %v", err)
			}
		}
		if !db.Migrator().HasIndex(&entities.Transaction{}, "idx_transactions_external_ref") {
			if err := db.Migrator().CreateIndex(&entities.Transaction{}, "idx_transactions_external_ref"); err != nil {
				log.Printf("Failed to create idx_transactions_external_ref index: %v", err)
			}
		}
	}

	if err := RunEmbeddedSQLMigrations(db); err != nil {
		return err
	}

	seedDefaultRoles(db)

	log.Println("Schema verification complete")
	return nil
}

func seedDefaultRoles(db *gorm.DB) {
	if !db.Migrator().HasTable(&entities.Role{}) {
		return
	}
	requiredRoles := []string{
		"SUPERADMIN",
		"CUSTOMER_SERVICE",
		"NOC",
		"TECHNICIAN",
		"FINANCE",
		"MANAJEMEN",
	}
	for _, roleName := range requiredRoles {
		var count int64
		if err := db.Model(&entities.Role{}).Where("UPPER(name) = ?", roleName).Count(&count).Error; err != nil {
			log.Printf("Failed to check role %s: %v", roleName, err)
			continue
		}
		if count == 0 {
			role := entities.Role{Name: roleName}
			if err := db.Create(&role).Error; err != nil {
				log.Printf("Failed to seed role %s: %v", roleName, err)
			}
		}
	}
}

func migrateInvoiceStatusColumn(db *gorm.DB) {
	if !db.Migrator().HasTable(&entities.Invoice{}) {
		return
	}

	columnTypes, err := db.Migrator().ColumnTypes(&entities.Invoice{})
	if err != nil {
		log.Printf("Failed to inspect invoice status column: %v", err)
		return
	}

	for _, column := range columnTypes {
		if !strings.EqualFold(column.Name(), "status") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(column.DatabaseTypeName()), "enum") {
			return
		}

		if err := db.Exec("ALTER TABLE `invoices` MODIFY COLUMN `status` VARCHAR(191) NOT NULL").Error; err != nil {
			log.Printf("Failed to migrate invoices.status to VARCHAR for partially paid invoices: %v", err)
			return
		}
		log.Println("Migrated invoices.status from ENUM to VARCHAR")
		return
	}
}
