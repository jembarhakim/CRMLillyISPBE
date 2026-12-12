package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"skripsi-be/internal/api/admin/bandwidth"
	"skripsi-be/internal/api/admin/incidents"
	"skripsi-be/internal/api/admin/invoice"
	"skripsi-be/internal/api/admin/items_transaction"
	"skripsi-be/internal/api/admin/optical"
	"skripsi-be/internal/api/admin/recurring_invoice"
	ticketapi "skripsi-be/internal/api/ticket"
	"skripsi-be/internal/config/database"
	"skripsi-be/internal/isolation"
	"skripsi-be/internal/network"
	"skripsi-be/internal/notifications"
	"skripsi-be/internal/services"
	"skripsi-be/internal/worker"
)

func main() {
	log.Println("[worker] Starting standalone CRM Lilly ISP background worker...")

	db := database.GetDB()
	if err := database.AutoMigrate(); err != nil {
		if strings.EqualFold(strings.TrimSpace(os.Getenv("MIGRATION_FAIL_FAST")), "false") {
			log.Printf("[worker] WARNING: startup migration error: %v", err)
		} else {
			log.Fatalf("[worker] startup migration failed: %v", err)
		}
	}

	// Ensure default RouterOS connection is initialized for router_jobs & auto-isolation.
	connectInitialRouter()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Dedicated retryable queue workers
	go notifications.StartWorker(db)
	go services.StartRouterJobWorker(db)

	autoIsolirInterval := 24 * time.Hour
	if raw := strings.TrimSpace(os.Getenv("AUTO_ISOLATION_INTERVAL_MINUTES")); raw != "" {
		if mins, err := strconv.Atoi(raw); err == nil && mins >= 1 {
			autoIsolirInterval = time.Duration(mins) * time.Minute
		}
	}

	runner := worker.NewRunner(
		db,
		worker.JobSpec{
			Name:           "recurring_invoices_and_reminders",
			Interval:       1 * time.Minute,
			MaxRetries:     2,
			BaseBackoff:    2 * time.Second,
			RunImmediately: true,
			Run: func(_ context.Context) (string, error) {
				repo := recurring_invoice.NewAdminRecurringInvoiceRepository(db)
				created, err := repo.ProcessDueRecurringInvoices()
				if err != nil {
					return "", fmt.Errorf("recurring invoices: %w", err)
				}
				reminded, remErr := notifications.NewService(db).EnqueueInvoiceReminders(time.Now())
				if remErr != nil {
					return fmt.Sprintf("invoices=%d", created), fmt.Errorf("invoice reminders: %w", remErr)
				}
				if created == 0 && reminded == 0 {
					return "", nil
				}
				return fmt.Sprintf("generated_invoices=%d queued_reminders=%d", created, reminded), nil
			},
		},
		worker.JobSpec{
			Name:           "overdue_auto_isolation",
			Interval:       autoIsolirInterval,
			MaxRetries:     2,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(jobCtx context.Context) (string, error) {
				cfg := isolation.LoadConfig()
				if !cfg.AutoEnabled {
					return "", nil
				}
				ctrl, err := network.ResolveDefaultController(db)
				if err != nil {
					return "", err
				}
				report, err := isolation.RunOverdueIsolation(jobCtx, db, ctrl, isolation.RunOptions{
					DryRun:      false,
					ActorUserID: "system:worker-auto-isolation",
				})
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("candidates=%d isolated=%d failed=%d", report.CandidateCount, report.IsolatedCount, report.FailedCount), nil
			},
		},
		worker.JobSpec{
			Name:           "work_order_sla_escalation",
			Interval:       15 * time.Minute,
			MaxRetries:     2,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				escalated, err := ticketapi.CheckAndEscalateOverdueWOs(db, time.Now())
				if err != nil {
					return "", err
				}
				if escalated == 0 {
					return "", nil
				}
				return fmt.Sprintf("escalated=%d", escalated), nil
			},
		},
		worker.JobSpec{
			Name:           "mass_incident_detector",
			Interval:       1 * time.Minute,
			MaxRetries:     1,
			BaseBackoff:    3 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				created, resolved, err := incidents.EvaluateMassIncidents(db, 5, 3)
				if err != nil {
					return "", err
				}
				if created == 0 && resolved == 0 {
					return "", nil
				}
				return fmt.Sprintf("created=%d resolved=%d", created, resolved), nil
			},
		},
		worker.JobSpec{
			Name:           "optical_threshold_monitor",
			Interval:       10 * time.Minute,
			MaxRetries:     1,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				sent, err := optical.EvaluateOpticalAlerts(db, time.Now())
				if err != nil {
					return "", err
				}
				if sent == 0 {
					return "", nil
				}
				return fmt.Sprintf("alerts=%d", sent), nil
			},
		},
		worker.JobSpec{
			Name:           "minimum_stock_alert",
			Interval:       1 * time.Hour,
			MaxRetries:     1,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				alerted, err := items_transaction.CheckAndAlertLowStock(db, time.Now())
				if err != nil {
					return "", err
				}
				if alerted == 0 {
					return "", nil
				}
				return fmt.Sprintf("alerted=%d", alerted), nil
			},
		},
		worker.JobSpec{
			Name:           "late_fee_processor",
			Interval:       6 * time.Hour,
			MaxRetries:     1,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				rep, err := invoice.ApplyLateFees(db, time.Now(), false, false)
				if err != nil {
					return "", err
				}
				if rep.AppliedCount == 0 {
					return "", nil
				}
				return fmt.Sprintf("applied=%d total=%d", rep.AppliedCount, rep.TotalFeeAmount), nil
			},
		},
		worker.JobSpec{
			Name:           "bandwidth_retention_pruner",
			Interval:       12 * time.Hour,
			MaxRetries:     1,
			BaseBackoff:    5 * time.Second,
			RunImmediately: false,
			Run: func(_ context.Context) (string, error) {
				deleted, err := bandwidth.PruneOldSamples(db, 30)
				if err != nil {
					return "", err
				}
				if deleted == 0 {
					return "", nil
				}
				return fmt.Sprintf("pruned=%d", deleted), nil
			},
		},
	)

	runner.Start(ctx)
	log.Println("[worker] Shutdown complete")
}

func connectInitialRouter() {
	if _, err := network.ResolveDefaultController(database.GetDB()); err == nil {
		log.Println("[worker] connected to default encrypted router controller")
		return
	}

	host := strings.TrimSpace(os.Getenv("MIKROTIK_HOST"))
	username := strings.TrimSpace(os.Getenv("MIKROTIK_USERNAME"))
	password := os.Getenv("MIKROTIK_PASSWORD")
	if host == "" || username == "" || password == "" {
		log.Println("[worker] no RouterOS env/DB credentials configured at startup")
		return
	}

	port := 8783
	if portStr := strings.TrimSpace(os.Getenv("MIKROTIK_API_PORT")); portStr != "" {
		if parsed, err := strconv.Atoi(portStr); err == nil && parsed > 0 && parsed <= 65535 {
			port = parsed
		}
	}
	useTLS, _ := strconv.ParseBool(os.Getenv("MIKROTIK_API_USE_TLS"))
	client, err := services.ConnectRouterOSAPI(services.RouterOSAPIConfig{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		UseTLS:   useTLS,
	})
	if err != nil {
		log.Printf("[worker] RouterOS initial connect failed: %v", err)
		return
	}
	services.SetSharedRouterOSAPI(client)
	log.Printf("[worker] connected to RouterOS API %s:%d", host, port)
}
