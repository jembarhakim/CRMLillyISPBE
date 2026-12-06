package moota

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"strings"

	admininvoice "skripsi-be/internal/api/admin/invoice"
	"skripsi-be/internal/audit"
	"skripsi-be/internal/models/entities"

	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

var ErrInvalidMootaSignature = errors.New("invalid moota webhook signature or token")

type ReconcileSummary struct {
	Processed        int `json:"processed"`
	SkippedDuplicate int `json:"skipped_duplicate"`
	Unmatched        int `json:"unmatched"`
}

type WebhookMootaServiceInterface interface {
	GetAllWebhookMootaService() ([]entities.Areas, error)
	CreateWebhookMootaService(request []CreateWebhookMootaRequest) (ReconcileSummary, error)
	GetByIdWebhookMootaService(request IdWebhookMootaRequest) (entities.Areas, error)
	UpdateWebhookMootaService(request UpdateWebhookMootaRequest) (entities.Areas, error)
	DeleteWebhookMootaService(request IdWebhookMootaRequest) (entities.Areas, error)
}

type WebhookMootaServiceStruct struct {
	repository    WebhookMootaRepositoryInterface
	secret        string
	onInvoicePaid func(db *gorm.DB, invoice entities.Invoice)
}

func NewWebhookMootaService(repository WebhookMootaRepositoryInterface) *WebhookMootaServiceStruct {
	return &WebhookMootaServiceStruct{
		repository:    repository,
		onInvoicePaid: admininvoice.EnqueuePaidInvoiceActions,
	}
}

func VerifyMootaSignature(rawBody []byte, signatureHeader string, mutations []CreateWebhookMootaRequest, secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return true
	}
	sig := strings.TrimSpace(signatureHeader)
	if sig != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(rawBody)
		expected := hex.EncodeToString(mac.Sum(nil))
		provided := strings.ToLower(sig)
		if len(expected) == len(provided) && subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1 {
			return true
		}
	}
	for _, m := range mutations {
		tok := strings.TrimSpace(m.Token)
		if tok != "" && len(tok) == len(secret) && subtle.ConstantTimeCompare([]byte(tok), []byte(secret)) == 1 {
			return true
		}
	}
	return false
}

func (s WebhookMootaServiceStruct) resolveSecret() string {
	if strings.TrimSpace(s.secret) != "" {
		return strings.TrimSpace(s.secret)
	}
	return strings.TrimSpace(os.Getenv("MOOTA_WEBHOOK_SECRET"))
}

func (s WebhookMootaServiceStruct) GetAllWebhookMootaService() ([]entities.Areas, error) {
	return s.repository.FindWebhookMootaRepository()
}

func (s WebhookMootaServiceStruct) GetByIdWebhookMootaService(request IdWebhookMootaRequest) (entities.Areas, error) {
	area := entities.Areas{}
	if err := copier.Copy(&area, &request); err != nil {
		return area, err
	}
	return s.repository.FindByIdWebhookMootaRepository(request)
}

func (s WebhookMootaServiceStruct) CreateWebhookMootaService(request []CreateWebhookMootaRequest) (ReconcileSummary, error) {
	summary := ReconcileSummary{}
	db := s.repository.DB()

	for _, item := range request {
		mutationType := strings.ToUpper(strings.TrimSpace(item.Type))
		if mutationType != "" && mutationType != "CR" && mutationType != "CREDIT" {
			continue
		}
		res, err := s.repository.ReconcileMutation(item)
		if err != nil {
			return summary, err
		}
		if res.AlreadyProcessed {
			summary.SkippedDuplicate++
			continue
		}
		if !res.Matched {
			summary.Unmatched++
			continue
		}
		summary.Processed++
		if s.onInvoicePaid != nil {
			s.onInvoicePaid(db, res.Invoice)
		}
		_ = audit.Record(db, audit.Entry{
			ActorName: "system:moota-webhook",
			ActorRole: "SYSTEM",
			Action:    audit.ActionUpdate,
			Entity:    audit.EntityInvoice,
			RecordID:  res.Invoice.ID,
			OldValue:  map[string]any{"status": res.PreviousStatus},
			NewValue:  map[string]any{"status": res.Invoice.Status, "paid_at": res.Invoice.PaidAt, "mutation_id": item.Mutation_id},
			Metadata:  map[string]any{"provider": "moota", "bank_id": item.Bank_id},
		})
		_ = audit.Record(db, audit.Entry{
			ActorName: "system:moota-webhook",
			ActorRole: "SYSTEM",
			Action:    audit.ActionCreate,
			Entity:    audit.EntityTransaction,
			RecordID:  res.Transaction.ID,
			NewValue:  res.Transaction,
			Metadata:  map[string]any{"provider": "moota", "mutation_id": item.Mutation_id},
		})
	}

	return summary, nil
}

func (s WebhookMootaServiceStruct) UpdateWebhookMootaService(request UpdateWebhookMootaRequest) (entities.Areas, error) {
	return s.repository.UpdateWebhookMootaRepository(request)
}

func (s WebhookMootaServiceStruct) DeleteWebhookMootaService(request IdWebhookMootaRequest) (entities.Areas, error) {
	return s.repository.DeleteWebhookMootaRepository(request)
}
