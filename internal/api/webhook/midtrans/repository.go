package midtrans

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SettlementResult struct {
	Invoice          entities.Invoice
	Transaction      entities.Transaction
	PreviousStatus   entities.InvoiceStatus
	AlreadyProcessed bool
}

type WebhookMidtransRepositoryInterface interface {
	FindWebhookMidtransRepository() ([]entities.Areas, error)
	SettleMidtransPayment(orderID, transactionStatus, paymentType string, amount int64, paidAt time.Time) (SettlementResult, error)
	UpdatePaymentAttemptStatus(orderID, status string) error
	DB() *gorm.DB
}

type WebhookMidtransRepositoryStruct struct {
	db *gorm.DB
}

func NewWebhookMidtransRepository(db *gorm.DB) *WebhookMidtransRepositoryStruct {
	return &WebhookMidtransRepositoryStruct{db}
}

func (r WebhookMidtransRepositoryStruct) DB() *gorm.DB {
	return r.db
}

func (r WebhookMidtransRepositoryStruct) FindWebhookMidtransRepository() ([]entities.Areas, error) {
	areas := []entities.Areas{}
	tx := r.db.Find(&areas)
	if tx.Error != nil {
		return areas, tx.Error
	}
	return areas, nil
}

func resolveMidtransAccountID(tx *gorm.DB) (string, error) {
	for _, envKey := range []string{"MIDTRANS_ACCOUNT_ID", "DEFAULT_PAYMENT_ACCOUNT_ID"} {
		if id := strings.TrimSpace(os.Getenv(envKey)); id != "" {
			var acc entities.Accounts
			if err := tx.First(&acc, "id = ?", id).Error; err == nil {
				return acc.ID, nil
			}
		}
	}
	var acc entities.Accounts
	if err := tx.Order("createdAt ASC").First(&acc).Error; err != nil {
		return "", fmt.Errorf("no cash/bank account found for Midtrans settlement: %w", err)
	}
	return acc.ID, nil
}

// SettleMidtransPayment atomically marks the invoice paid, sets paid_at,
// creates a debit transaction with external_ref, and increments account saldo.
// Duplicate callbacks for the same order_id or already-paid invoice return AlreadyProcessed=true.
func (r WebhookMidtransRepositoryStruct) SettleMidtransPayment(orderID, transactionStatus, paymentType string, amount int64, paidAt time.Time) (SettlementResult, error) {
	var result SettlementResult
	externalRef := "midtrans:" + orderID

	err := r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Check external_ref idempotency first.
		var existingTx entities.Transaction
		if err := tx.Where("external_ref = ?", externalRef).First(&existingTx).Error; err == nil {
			var existingInv entities.Invoice
			_ = tx.First(&existingInv, "id = ?", existingTx.InvoiceID).Error
			result = SettlementResult{
				Invoice:          existingInv,
				Transaction:      existingTx,
				PreviousStatus:   existingInv.Status,
				AlreadyProcessed: true,
			}
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 2. Resolve invoice_id via payment_attempts (Core API VA) or directly as order_id (Snap).
		invoiceID := orderID
		var attempt entities.PaymentAttempt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", orderID).First(&attempt).Error; err == nil {
			invoiceID = attempt.InvoiceID
			if err := tx.Model(&attempt).Update("status", strings.ToLower(transactionStatus)).Error; err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 3. Lock invoice row.
		var invoice entities.Invoice
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&invoice, "id = ?", invoiceID).Error; err != nil {
			return fmt.Errorf("invoice %s not found: %w", invoiceID, err)
		}

		result.PreviousStatus = invoice.Status
		if invoice.Status == entities.InvoiceStatusPaid {
			result.Invoice = invoice
			result.AlreadyProcessed = true
			return nil
		}

		if amount <= 0 {
			amount = invoice.Amount
		}
		if paidAt.IsZero() {
			paidAt = time.Now()
		}

		accountID, err := resolveMidtransAccountID(tx)
		if err != nil {
			return err
		}

		// 4. Update invoice status & paid_at.
		if err := tx.Model(&invoice).Omit("InvoiceItems").Updates(map[string]any{
			"status":  entities.InvoiceStatusPaid,
			"paid_at": &paidAt,
			"link":    "",
		}).Error; err != nil {
			return err
		}
		invoice.Status = entities.InvoiceStatusPaid
		invoice.PaidAt = &paidAt

		// 5. Record debit transaction in cash ledger.
		method := "midtrans"
		if strings.TrimSpace(paymentType) != "" {
			method = "midtrans:" + strings.TrimSpace(paymentType)
		}
		trx := entities.Transaction{
			AccountID:   accountID,
			InvoiceID:   invoice.ID,
			TypeCash:    entities.TransactionsTypeCashInternet,
			TypeInOut:   entities.TransactionsTypeInOutIn,
			Description: fmt.Sprintf("Pembayaran Midtrans %s (Order %s)", invoice.ID, orderID),
			Amount:      amount,
			Category:    "midtrans_payment",
			Method:      method,
			ExternalRef: &externalRef,
		}
		if err := tx.Create(&trx).Error; err != nil {
			return err
		}

		// 6. Atomically increment account saldo.
		if err := tx.Model(&entities.Accounts{}).
			Where("id = ?", accountID).
			UpdateColumn("saldo", gorm.Expr("saldo + ?", amount)).Error; err != nil {
			return err
		}

		result.Invoice = invoice
		result.Transaction = trx
		result.AlreadyProcessed = false
		return nil
	})

	return result, err
}

func (r WebhookMidtransRepositoryStruct) UpdatePaymentAttemptStatus(orderID, status string) error {
	return r.db.Model(&entities.PaymentAttempt{}).
		Where("order_id = ?", orderID).
		Update("status", strings.ToLower(strings.TrimSpace(status))).Error
}
