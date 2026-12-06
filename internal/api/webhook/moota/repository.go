package moota

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"skripsi-be/internal/models/entities"

	"github.com/jinzhu/copier"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var uuidPattern = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

type MutationReconcileResult struct {
	Invoice          entities.Invoice
	Transaction      entities.Transaction
	PreviousStatus   entities.InvoiceStatus
	AlreadyProcessed bool
	Matched          bool
}

type WebhookMootaRepositoryInterface interface {
	FindWebhookMootaRepository() ([]entities.Areas, error)
	CreateWebhookMootaRepository(request CreateWebhookMootaRequest) (entities.Areas, error)
	FindByIdWebhookMootaRepository(request IdWebhookMootaRequest) (entities.Areas, error)
	UpdateWebhookMootaRepository(request UpdateWebhookMootaRequest) (entities.Areas, error)
	DeleteWebhookMootaRepository(request IdWebhookMootaRequest) (entities.Areas, error)
	ReconcileMutation(mutation CreateWebhookMootaRequest) (MutationReconcileResult, error)
	DB() *gorm.DB
}

type WebhookMootaRepositoryStruct struct {
	db *gorm.DB
}

func NewWebhookMootaRepository(db *gorm.DB) *WebhookMootaRepositoryStruct {
	return &WebhookMootaRepositoryStruct{db}
}

func (r WebhookMootaRepositoryStruct) DB() *gorm.DB {
	return r.db
}

func resolveMootaAccountID(tx *gorm.DB) (string, error) {
	for _, envKey := range []string{"MOOTA_ACCOUNT_ID", "DEFAULT_PAYMENT_ACCOUNT_ID"} {
		if id := strings.TrimSpace(os.Getenv(envKey)); id != "" {
			var acc entities.Accounts
			if err := tx.First(&acc, "id = ?", id).Error; err == nil {
				return acc.ID, nil
			}
		}
	}
	var acc entities.Accounts
	if err := tx.Order("createdAt ASC").First(&acc).Error; err != nil {
		return "", fmt.Errorf("no cash/bank account found for Moota reconciliation: %w", err)
	}
	return acc.ID, nil
}

func (r WebhookMootaRepositoryStruct) ReconcileMutation(mutation CreateWebhookMootaRequest) (MutationReconcileResult, error) {
	var result MutationReconcileResult
	mutationID := strings.TrimSpace(mutation.Mutation_id)
	if mutationID == "" || mutation.Amount <= 0 {
		return result, nil
	}
	externalRef := "moota:" + mutationID

	err := r.db.Transaction(func(tx *gorm.DB) error {
		// 1. Check idempotency by external_ref.
		var existingTx entities.Transaction
		if err := tx.Where("external_ref = ?", externalRef).First(&existingTx).Error; err == nil {
			result.AlreadyProcessed = true
			result.Transaction = existingTx
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 2. Try matching an unpaid/pending invoice by UUID in description first.
		var invoice entities.Invoice
		found := false
		if candidateID := uuidPattern.FindString(mutation.Description); candidateID != "" {
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND status IN ?", candidateID, []entities.InvoiceStatus{entities.InvoiceStatusUnpaid, entities.InvoiceStatusPending}).
				First(&invoice).Error
			if err == nil {
				found = true
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		// 3. Fallback: match unique unpaid/pending invoice with exact matching amount.
		if !found {
			var matches []entities.Invoice
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("amount = ? AND status IN ?", mutation.Amount, []entities.InvoiceStatus{entities.InvoiceStatusUnpaid, entities.InvoiceStatusPending}).
				Limit(2).Find(&matches).Error; err != nil {
				return err
			}
			if len(matches) == 1 {
				invoice = matches[0]
				found = true
			}
		}

		if !found {
			result.Matched = false
			return nil
		}

		accountID, err := resolveMootaAccountID(tx)
		if err != nil {
			return err
		}

		paidAt := time.Now()
		result.PreviousStatus = invoice.Status
		if err := tx.Model(&invoice).Omit("InvoiceItems").Updates(map[string]any{
			"status":  entities.InvoiceStatusPaid,
			"paid_at": &paidAt,
			"link":    "",
		}).Error; err != nil {
			return err
		}
		invoice.Status = entities.InvoiceStatusPaid
		invoice.PaidAt = &paidAt

		trx := entities.Transaction{
			AccountID:   accountID,
			InvoiceID:   invoice.ID,
			TypeCash:    entities.TransactionsTypeCashInternet,
			TypeInOut:   entities.TransactionsTypeInOutIn,
			Description: fmt.Sprintf("Pembayaran Moota %s (Mutasi %s)", invoice.ID, mutationID),
			Amount:      mutation.Amount,
			Category:    "moota_payment",
			Method:      "moota:bank_transfer",
			ExternalRef: &externalRef,
		}
		if err := tx.Create(&trx).Error; err != nil {
			return err
		}

		if err := tx.Model(&entities.Accounts{}).
			Where("id = ?", accountID).
			UpdateColumn("saldo", gorm.Expr("saldo + ?", mutation.Amount)).Error; err != nil {
			return err
		}

		result.Invoice = invoice
		result.Transaction = trx
		result.Matched = true
		return nil
	})

	return result, err
}

func (r WebhookMootaRepositoryStruct) FindWebhookMootaRepository() ([]entities.Areas, error) {
	areas := []entities.Areas{}
	tx := r.db.Find(&areas)
	if tx.Error != nil {
		return areas, tx.Error
	}
	return areas, nil
}

func (r WebhookMootaRepositoryStruct) FindByIdWebhookMootaRepository(request IdWebhookMootaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	tx := r.db.First(&area, "id = ?", request.Id)
	if tx.Error != nil {
		return area, tx.Error
	}
	return area, nil
}

func (r WebhookMootaRepositoryStruct) CreateWebhookMootaRepository(request CreateWebhookMootaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	copier.Copy(&area, &request)
	tx := r.db.Create(&area)
	if tx.Error != nil {
		return entities.Areas{}, tx.Error
	}
	return area, nil
}

func (r WebhookMootaRepositoryStruct) UpdateWebhookMootaRepository(request UpdateWebhookMootaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	tx := r.db.First(&area, "id = ?", request.Id)
	if tx.Error != nil {
		return area, tx.Error
	}
	copier.Copy(&area, &request)
	r.db.Save(&area)
	return area, nil
}

func (r WebhookMootaRepositoryStruct) DeleteWebhookMootaRepository(request IdWebhookMootaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	tx := r.db.First(&area, "id = ?", request.Id)
	if tx.Error != nil {
		return area, tx.Error
	}
	tx = r.db.Delete(&area)
	if tx.Error != nil {
		return area, tx.Error
	}
	return area, nil
}
