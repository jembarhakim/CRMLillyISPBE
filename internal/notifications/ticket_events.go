package notifications

import (
	"fmt"
	"log"
	"os"
	"strings"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

func evaluationLinkForTicket(ticketID uint64) string {
	baseURL := strings.TrimSpace(os.Getenv("PUBLIC_APP_URL"))
	if baseURL == "" {
		baseURL = strings.TrimSpace(os.Getenv("CUSTOMER_PORTAL_URL"))
	}
	if baseURL == "" {
		baseURL = "http://rndpolije.lilly.net.id"
	}
	return fmt.Sprintf("%s/customer/tickets?ticket=%d&feedback=1", strings.TrimRight(baseURL, "/"), ticketID)
}

func QueueTicketCreated(db *gorm.DB, ticket *entities.TroubleTicket) {
	if ticket == nil || ticket.CustomerID == "" {
		return
	}
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", ticket.CustomerID).Error; err != nil {
		log.Printf("[notifications] unable to load ticket customer %s: %v", ticket.CustomerID, err)
		return
	}
	vars := map[string]any{
		"nama_pelanggan": customer.Name,
		"no_tiket":       ticket.ID,
		"ringkasan":      ticket.Title,
	}
	deduplicationKey := fmt.Sprintf("ticket:%d:created", ticket.ID)
	logEnqueue(NewService(db).EnqueueCustomer(ticket.CustomerID, "ticket_created", vars, deduplicationKey, ""), fmt.Sprintf("ticket %d created", ticket.ID))
}

func QueueTicketInProgress(db *gorm.DB, ticket *entities.TroubleTicket) {
	if ticket == nil || ticket.CustomerID == "" {
		return
	}
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", ticket.CustomerID).Error; err != nil {
		log.Printf("[notifications] unable to load ticket customer %s: %v", ticket.CustomerID, err)
		return
	}
	vars := map[string]any{"nama_pelanggan": customer.Name, "no_tiket": ticket.ID}
	deduplicationKey := fmt.Sprintf("ticket:%d:in-progress", ticket.ID)
	logEnqueue(NewService(db).EnqueueCustomer(ticket.CustomerID, "ticket_in_progress", vars, deduplicationKey, ""), fmt.Sprintf("ticket %d progress", ticket.ID))
}

func QueueTicketAccepted(db *gorm.DB, ticket *entities.TroubleTicket, technicianID string) {
	if ticket == nil {
		return
	}
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", ticket.CustomerID).Error; err != nil {
		log.Printf("[notifications] unable to load ticket customer %s: %v", ticket.CustomerID, err)
		return
	}
	var technician entities.User
	if err := db.First(&technician, "id = ?", technicianID).Error; err != nil {
		log.Printf("[notifications] unable to load technician %s: %v", technicianID, err)
		return
	}
	mapsLink := ""
	if customer.Latitude != 0 || customer.Longitude != 0 {
		mapsLink = fmt.Sprintf("https://maps.google.com/?q=%f,%f", customer.Latitude, customer.Longitude)
	}
	vars := map[string]any{
		"nama_pelanggan":   customer.Name,
		"nama_teknisi":     technician.Name,
		"no_tiket":         ticket.ID,
		"alamat":           customer.Address,
		"telepon":          customer.Phone,
		"link_maps":        mapsLink,
		"jadwal_kunjungan": "segera dikonfirmasi oleh teknisi",
	}
	service := NewService(db)
	technicianDeduplicationKey := fmt.Sprintf("ticket:%d:assigned:%s", ticket.ID, technicianID)
	customerDeduplicationKey := fmt.Sprintf("ticket:%d:scheduled", ticket.ID)
	logEnqueue(service.Enqueue(technician.Phone, "work_order_assigned", vars, technicianDeduplicationKey, ""), fmt.Sprintf("ticket %d technician assignment", ticket.ID))
	logEnqueue(service.EnqueueCustomer(ticket.CustomerID, "work_order_scheduled", vars, customerDeduplicationKey, ""), fmt.Sprintf("ticket %d schedule confirmation", ticket.ID))
}

func QueueTicketCompleted(db *gorm.DB, ticket *entities.TroubleTicket, templateKey string) {
	if ticket == nil || ticket.CustomerID == "" {
		return
	}
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", ticket.CustomerID).Error; err != nil {
		log.Printf("[notifications] unable to load ticket customer %s: %v", ticket.CustomerID, err)
		return
	}
	vars := map[string]any{"nama_pelanggan": customer.Name, "no_tiket": ticket.ID}
	if templateKey == "ticket_resolved" {
		vars["link_evaluasi"] = evaluationLinkForTicket(ticket.ID)
	}
	deduplicationKey := fmt.Sprintf("ticket:%d:%s", ticket.ID, templateKey)
	logEnqueue(NewService(db).EnqueueCustomer(ticket.CustomerID, templateKey, vars, deduplicationKey, ""), fmt.Sprintf("ticket %d completed", ticket.ID))
}

func QueueTicketOTW(db *gorm.DB, ticket *entities.TroubleTicket, technicianID string) {
	if db == nil || ticket == nil || ticket.CustomerID == "" {
		return
	}
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", ticket.CustomerID).Error; err != nil {
		log.Printf("[notifications] unable to load ticket customer %s: %v", ticket.CustomerID, err)
		return
	}
	techName := "Teknisi"
	if strings.TrimSpace(technicianID) != "" {
		var tech entities.User
		if err := db.Select("id", "name").First(&tech, "id = ?", technicianID).Error; err == nil && strings.TrimSpace(tech.Name) != "" {
			techName = tech.Name
		}
	}
	vars := map[string]any{
		"nama_pelanggan": customer.Name,
		"nama_teknisi":   techName,
		"no_tiket":       ticket.ID,
	}
	dedupKey := fmt.Sprintf("ticket:%d:otw:%s", ticket.ID, technicianID)
	logEnqueue(NewService(db).EnqueueCustomer(ticket.CustomerID, "work_order_otw", vars, dedupKey, ""), fmt.Sprintf("ticket %d OTW", ticket.ID))
}

func QueuePSBInstallationEvent(db *gorm.DB, installation *entities.CustomerInstallation) {
	if db == nil || installation == nil || installation.CustomerID == nil || strings.TrimSpace(*installation.CustomerID) == "" {
		return
	}
	customerID := strings.TrimSpace(*installation.CustomerID)
	var customer entities.Customer
	if err := db.First(&customer, "id = ?", customerID).Error; err != nil {
		log.Printf("[notifications] unable to load PSB customer %s: %v", customerID, err)
		return
	}

	status := strings.ToLower(strings.TrimSpace(installation.Status))
	techName := "Tim Teknisi"
	if installation.TechnicianID != nil && strings.TrimSpace(*installation.TechnicianID) != "" {
		var tech entities.User
		if err := db.Select("id", "name").First(&tech, "id = ?", *installation.TechnicianID).Error; err == nil && strings.TrimSpace(tech.Name) != "" {
			techName = tech.Name
		}
	}

	svc := NewService(db)
	if installation.InstallationCompletedAt != nil || status == "completed" || status == "done" || status == "active" || status == "installed" {
		vars := map[string]any{"nama_pelanggan": customer.Name}
		dedup := fmt.Sprintf("psb:%s:completed", installation.ID)
		logEnqueue(svc.EnqueueCustomer(customerID, "psb_completed", vars, dedup, ""), fmt.Sprintf("psb %s completed", installation.ID))
		return
	}

	scheduleText := "segera dikonfirmasi oleh teknisi"
	if installation.OnAirDate != nil {
		scheduleText = installation.OnAirDate.Format("2006-01-02")
	} else if installation.ServiceReadyDate != nil {
		scheduleText = installation.ServiceReadyDate.Format("2006-01-02")
	}
	if installation.TechnicianID != nil || installation.OnAirDate != nil || status == "scheduled" || status == "ongoing" || status == "pending" {
		vars := map[string]any{
			"nama_pelanggan":   customer.Name,
			"nama_teknisi":     techName,
			"jadwal_kunjungan": scheduleText,
		}
		dedup := fmt.Sprintf("psb:%s:scheduled", installation.ID)
		logEnqueue(svc.EnqueueCustomer(customerID, "psb_scheduled", vars, dedup, ""), fmt.Sprintf("psb %s scheduled", installation.ID))
	}
}

func logEnqueue(err error, context string) {
	if err != nil {
		log.Printf("[notifications] %s: %v", context, err)
	}
}
