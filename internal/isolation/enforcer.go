package isolation

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"
	"skripsi-be/internal/network"

	"gorm.io/gorm"
)

// Config governs overdue Walled Garden / PPPoE / Hotspot isolation enforcement (PAY-05).
type Config struct {
	AutoEnabled     bool   `json:"auto_enabled"`
	GracePeriodDays int    `json:"grace_period_days"`
	AddressList     string `json:"address_list"`
	PPPProfile      string `json:"ppp_profile"`
}

func LoadConfig() Config {
	grace := 3
	if raw := strings.TrimSpace(os.Getenv("ISOLIR_GRACE_PERIOD_DAYS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			grace = parsed
		}
	}
	listName := strings.TrimSpace(os.Getenv("ISOLIR_ADDRESS_LIST"))
	if listName == "" {
		listName = "ISOLIR"
	}
	profile := strings.TrimSpace(os.Getenv("ISOLIR_PPP_PROFILE"))
	if profile == "" {
		profile = "ISOLIR"
	}
	autoEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("AUTO_ISOLATION_ENABLED")), "true")
	return Config{
		AutoEnabled:     autoEnabled,
		GracePeriodDays: grace,
		AddressList:     listName,
		PPPProfile:      profile,
	}
}

// IsOverduePastGrace reports whether dueDate has exceeded the configured grace period.
func IsOverduePastGrace(dueDate *time.Time, now time.Time, graceDays int) (bool, int) {
	if dueDate == nil {
		return false, 0
	}
	if graceDays < 0 {
		graceDays = 0
	}
	dueDay := time.Date(dueDate.Year(), dueDate.Month(), dueDate.Day(), 0, 0, 0, 0, now.Location())
	cutoff := dueDay.AddDate(0, 0, graceDays)
	if now.Before(cutoff) {
		return false, 0
	}
	daysOverdue := int(now.Sub(dueDay).Hours() / 24)
	if daysOverdue < 0 {
		daysOverdue = 0
	}
	return true, daysOverdue
}

type RunOptions struct {
	DryRun          bool
	GracePeriodDays *int
	ActorUserID     string
	Now             time.Time
}

type CandidateResult struct {
	CustomerID    string   `json:"customer_id"`
	CustomerName  string   `json:"customer_name"`
	InvoiceID     string   `json:"invoice_id"`
	Amount        int64    `json:"amount"`
	DaysOverdue   int      `json:"days_overdue"`
	IPAddresses   []string `json:"ip_addresses,omitempty"`
	MACAddresses  []string `json:"mac_addresses,omitempty"`
	PPPoEAccounts []string `json:"pppoe_accounts,omitempty"`
	Action        string   `json:"action"`
	Outcome       string   `json:"outcome"`
}

type RunReport struct {
	DryRun          bool              `json:"dry_run"`
	GracePeriodDays int               `json:"grace_period_days"`
	AddressList     string            `json:"address_list"`
	PPPProfile      string            `json:"ppp_profile"`
	EvaluatedCount  int               `json:"evaluated_count"`
	CandidateCount  int               `json:"candidate_count"`
	IsolatedCount   int               `json:"isolated_count"`
	SkippedCount    int               `json:"skipped_count"`
	FailedCount     int               `json:"failed_count"`
	Candidates      []CandidateResult `json:"candidates"`
}

func isCustomerAlreadySuspended(servicesList []entities.CustomerService) bool {
	if len(servicesList) == 0 {
		return false
	}
	hasSuspended := false
	for _, svc := range servicesList {
		if strings.EqualFold(svc.UserStatus, "Suspended") {
			hasSuspended = true
			continue
		}
		if !strings.EqualFold(svc.UserStatus, "Inactive") {
			return false
		}
	}
	return hasSuspended
}

func hasLatestCompletedIsolationLog(db *gorm.DB, customerID string) bool {
	var last entities.CustomerIsolationLog
	err := db.Where("customer_id = ?", customerID).
		Order("created_at DESC").
		Limit(1).
		First(&last).Error
	if err != nil {
		return false
	}
	return strings.EqualFold(last.Action, "isolate") && strings.EqualFold(last.Result, "isolated")
}

func buildTargetsForCustomer(cfg Config, customerID string, servicesList []entities.CustomerService, devices []entities.NetworkDevice) []network.IsolateTarget {
	ipSet := map[string]struct{}{}
	macSet := map[string]struct{}{}
	pppSet := map[string]struct{}{}

	for _, svc := range servicesList {
		if strings.EqualFold(svc.UserStatus, "Inactive") {
			continue
		}
		if svc.IPAddress != nil && strings.TrimSpace(*svc.IPAddress) != "" {
			ipSet[strings.TrimSpace(*svc.IPAddress)] = struct{}{}
		}
		if svc.MACAddress != nil && strings.TrimSpace(*svc.MACAddress) != "" {
			macSet[strings.ToUpper(strings.TrimSpace(*svc.MACAddress))] = struct{}{}
		}
		if svc.UserLogin != nil && strings.TrimSpace(*svc.UserLogin) != "" {
			pppSet[strings.TrimSpace(*svc.UserLogin)] = struct{}{}
		}
	}
	for _, dev := range devices {
		if dev.IPStatic != nil && strings.TrimSpace(*dev.IPStatic) != "" {
			ipSet[strings.TrimSpace(*dev.IPStatic)] = struct{}{}
		}
		if dev.MacAddress != nil && strings.TrimSpace(*dev.MacAddress) != "" {
			macSet[strings.ToUpper(strings.TrimSpace(*dev.MacAddress))] = struct{}{}
		}
	}

	var ips, macs, ppps []string
	for ip := range ipSet {
		ips = append(ips, ip)
	}
	for mac := range macSet {
		macs = append(macs, mac)
	}
	for ppp := range pppSet {
		ppps = append(ppps, ppp)
	}

	maxLen := len(ips)
	if len(macs) > maxLen {
		maxLen = len(macs)
	}
	if len(ppps) > maxLen {
		maxLen = len(ppps)
	}
	if maxLen == 0 {
		return nil
	}

	targets := make([]network.IsolateTarget, 0, maxLen)
	for i := 0; i < maxLen; i++ {
		t := network.IsolateTarget{
			CustomerID:  customerID,
			AddressList: cfg.AddressList,
			PPPProfile:  cfg.PPPProfile,
			Comment:     "AUTO-ISOLIR billing overdue",
		}
		if i < len(ips) {
			t.IPAddress = ips[i]
		}
		if i < len(macs) {
			t.MACAddress = macs[i]
		}
		if i < len(ppps) {
			t.PPPoEUsername = ppps[i]
		}
		targets = append(targets, t)
	}
	return targets
}

// RunOverdueIsolation evaluates overdue invoices past the grace period and either simulates (DryRun)
// or isolates subscribers via RouterController Walled Garden / PPPoE / Hotspot binding.
func RunOverdueIsolation(ctx context.Context, db *gorm.DB, controller network.RouterController, opts RunOptions) (RunReport, error) {
	if db == nil {
		return RunReport{}, fmt.Errorf("database connection is nil")
	}
	cfg := LoadConfig()
	if opts.GracePeriodDays != nil && *opts.GracePeriodDays >= 0 {
		cfg.GracePeriodDays = *opts.GracePeriodDays
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	report := RunReport{
		DryRun:          opts.DryRun,
		GracePeriodDays: cfg.GracePeriodDays,
		AddressList:     cfg.AddressList,
		PPPProfile:      cfg.PPPProfile,
		Candidates:      make([]CandidateResult, 0),
	}

	var invoices []entities.Invoice
	if err := db.Preload("Customer").
		Where("status IN ? AND due_date IS NOT NULL AND customer_id IS NOT NULL", []entities.InvoiceStatus{
			entities.InvoiceStatusUnpaid,
			entities.InvoiceStatusPartiallyPaid,
			entities.InvoiceStatusPending,
		}).
		Order("due_date ASC").
		Find(&invoices).Error; err != nil {
		return report, fmt.Errorf("query overdue invoices: %w", err)
	}

	report.EvaluatedCount = len(invoices)
	seenCustomer := make(map[string]bool)

	for _, inv := range invoices {
		if inv.CustomerID == nil || strings.TrimSpace(*inv.CustomerID) == "" {
			continue
		}
		custID := strings.TrimSpace(*inv.CustomerID)
		if seenCustomer[custID] {
			continue
		}
		overdue, daysOverdue := IsOverduePastGrace(inv.DueDate, now, cfg.GracePeriodDays)
		if !overdue {
			continue
		}
		seenCustomer[custID] = true

		var servicesList []entities.CustomerService
		_ = db.Where("customer_id = ?", custID).Find(&servicesList).Error
		var devices []entities.NetworkDevice
		_ = db.Where("customer_id = ?", custID).Find(&devices).Error

		targets := buildTargetsForCustomer(cfg, custID, servicesList, devices)
		custName := custID
		if inv.Customer != nil && inv.Customer.Name != "" {
			custName = inv.Customer.Name
		}

		cand := CandidateResult{
			CustomerID:   custID,
			CustomerName: custName,
			InvoiceID:    inv.ID,
			Amount:       inv.Amount,
			DaysOverdue:  daysOverdue,
			Action:       fmt.Sprintf("walled_garden(%s/%s)", cfg.AddressList, cfg.PPPProfile),
		}
		for _, t := range targets {
			if t.IPAddress != "" {
				cand.IPAddresses = append(cand.IPAddresses, t.IPAddress)
			}
			if t.MACAddress != "" {
				cand.MACAddresses = append(cand.MACAddresses, t.MACAddress)
			}
			if t.PPPoEUsername != "" {
				cand.PPPoEAccounts = append(cand.PPPoEAccounts, t.PPPoEUsername)
			}
		}

		report.CandidateCount++
		alreadyIsolated := isCustomerAlreadySuspended(servicesList) || (len(servicesList) == 0 && hasLatestCompletedIsolationLog(db, custID))
		if alreadyIsolated {
			cand.Outcome = "skipped: already isolated"
			report.SkippedCount++
			report.Candidates = append(report.Candidates, cand)
			continue
		}
		if len(targets) == 0 {
			cand.Outcome = "skipped: no endpoint IP/MAC/PPPoE"
			report.SkippedCount++
			report.Candidates = append(report.Candidates, cand)
			continue
		}

		if opts.DryRun {
			cand.Outcome = "dry_run: eligible for isolation"
			report.Candidates = append(report.Candidates, cand)
			continue
		}

		if controller == nil {
			cand.Outcome = "failed: no connected router controller"
			report.FailedCount++
			report.Candidates = append(report.Candidates, cand)
			continue
		}

		var errs []string
		for _, target := range targets {
			if err := controller.Isolate(ctx, target); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if len(errs) > 0 {
			cand.Outcome = "failed: " + strings.Join(errs, "; ")
			report.FailedCount++
		} else {
			cand.Outcome = "isolated"
			report.IsolatedCount++
			_ = db.Model(&entities.CustomerService{}).
				Where("customer_id = ? AND user_status = ?", custID, "Active").
				Update("user_status", "Suspended").Error
		}

		performedBy := strings.TrimSpace(opts.ActorUserID)
		if performedBy == "" {
			performedBy = "system:auto-isolation"
		}
		_ = db.Create(&entities.CustomerIsolationLog{
			CustomerID:   custID,
			Action:       "isolate",
			Reason:       fmt.Sprintf("Auto-isolir tagihan %s melewati grace period (%d hari)", inv.ID, daysOverdue),
			MacAddresses: strings.Join(cand.MACAddresses, ", "),
			Result:       cand.Outcome,
			PerformedBy:  performedBy,
		}).Error

		report.Candidates = append(report.Candidates, cand)
	}

	return report, nil
}
