package midtrans

import (
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	admininvoice "skripsi-be/internal/api/admin/invoice"
	"skripsi-be/internal/audit"
	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

var (
	ErrMisconfigured    = errors.New("MIDTRANS_SERVER_KEY is not configured")
	ErrInvalidSignature = errors.New("invalid midtrans signature_key")
	ErrBadPayload       = errors.New("invalid midtrans notification payload")
)

type WebhookResult struct {
	Action           string `json:"action"`
	InvoiceID        string `json:"invoice_id,omitempty"`
	AlreadyProcessed bool   `json:"already_processed"`
}

type WebhookMidtransServiceInterface interface {
	GetAllWebhookMidtransService() ([]entities.Areas, error)
	ReceivedWebhookMidtransService(request *MidtransNotification) (WebhookResult, error)
}

type WebhookMidtransServiceStruct struct {
	repository    WebhookMidtransRepositoryInterface
	serverKey     string
	onInvoicePaid func(db *gorm.DB, invoice entities.Invoice)
}

func NewWebhookMidtransService(repository WebhookMidtransRepositoryInterface) *WebhookMidtransServiceStruct {
	return &WebhookMidtransServiceStruct{
		repository:    repository,
		onInvoicePaid: admininvoice.EnqueuePaidInvoiceActions,
	}
}

// VerifyMidtransSignature checks SHA512(order_id + status_code + gross_amount + server_key).
func VerifyMidtransSignature(orderID, statusCode, grossAmount, signatureKey, serverKey string) bool {
	if orderID == "" || statusCode == "" || grossAmount == "" || signatureKey == "" || serverKey == "" {
		return false
	}
	raw := orderID + statusCode + grossAmount + serverKey
	sum := sha512.Sum512([]byte(raw))
	expected := hex.EncodeToString(sum[:])
	provided := strings.ToLower(strings.TrimSpace(signatureKey))
	if len(expected) != len(provided) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func (s WebhookMidtransServiceStruct) resolveServerKey() string {
	if strings.TrimSpace(s.serverKey) != "" {
		return strings.TrimSpace(s.serverKey)
	}
	return strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY"))
}

func (s WebhookMidtransServiceStruct) GetAllWebhookMidtransService() ([]entities.Areas, error) {
	return s.repository.FindWebhookMidtransRepository()
}

func (s WebhookMidtransServiceStruct) ReceivedWebhookMidtransService(request *MidtransNotification) (WebhookResult, error) {
	if request == nil || strings.TrimSpace(request.OrderID) == "" ||
		strings.TrimSpace(request.StatusCode) == "" ||
		strings.TrimSpace(request.GrossAmount) == "" {
		return WebhookResult{}, fmt.Errorf("%w: order_id, status_code, and gross_amount are required", ErrBadPayload)
	}

	serverKey := s.resolveServerKey()
	if serverKey == "" {
		return WebhookResult{}, ErrMisconfigured
	}

	if !VerifyMidtransSignature(request.OrderID, request.StatusCode, request.GrossAmount, request.SignatureKey, serverKey) {
		return WebhookResult{}, ErrInvalidSignature
	}

	txStatus := strings.ToLower(strings.TrimSpace(request.TransactionStatus))
	fraudStatus := strings.ToLower(strings.TrimSpace(request.FraudStatus))

	isPaid := txStatus == "settlement" || (txStatus == "capture" && (fraudStatus == "" || fraudStatus == "accept"))
	if !isPaid {
		switch txStatus {
		case "expire", "cancel", "deny", "failure":
			if err := s.repository.UpdatePaymentAttemptStatus(request.OrderID, txStatus); err != nil {
				return WebhookResult{}, err
			}
			return WebhookResult{Action: "attempt_updated"}, nil
		default:
			return WebhookResult{Action: "ignored"}, nil
		}
	}

	parsedAmount, err := strconv.ParseFloat(strings.TrimSpace(request.GrossAmount), 64)
	if err != nil {
		return WebhookResult{}, fmt.Errorf("%w: invalid gross_amount: %v", ErrBadPayload, err)
	}
	amount := int64(math.Round(parsedAmount))
	paidAt := parseMidtransTime(request.SettlementTime, request.TransactionTime)

	settlement, err := s.repository.SettleMidtransPayment(
		strings.TrimSpace(request.OrderID),
		txStatus,
		strings.TrimSpace(request.PaymentType),
		amount,
		paidAt,
	)
	if err != nil {
		return WebhookResult{}, err
	}

	if settlement.AlreadyProcessed {
		return WebhookResult{
			Action:           "already_processed",
			InvoiceID:        settlement.Invoice.ID,
			AlreadyProcessed: true,
		}, nil
	}

	db := s.repository.DB()
	if s.onInvoicePaid != nil {
		s.onInvoicePaid(db, settlement.Invoice)
	}

	_ = audit.Record(db, audit.Entry{
		ActorName: "system:midtrans-webhook",
		ActorRole: "SYSTEM",
		Action:    audit.ActionUpdate,
		Entity:    audit.EntityInvoice,
		RecordID:  settlement.Invoice.ID,
		OldValue:  map[string]any{"status": settlement.PreviousStatus},
		NewValue:  map[string]any{"status": settlement.Invoice.Status, "paid_at": settlement.Invoice.PaidAt, "order_id": request.OrderID},
		Metadata:  map[string]any{"provider": "midtrans", "payment_type": request.PaymentType, "transaction_id": request.TransactionID},
	})
	_ = audit.Record(db, audit.Entry{
		ActorName: "system:midtrans-webhook",
		ActorRole: "SYSTEM",
		Action:    audit.ActionCreate,
		Entity:    audit.EntityTransaction,
		RecordID:  settlement.Transaction.ID,
		NewValue:  settlement.Transaction,
		Metadata:  map[string]any{"provider": "midtrans", "order_id": request.OrderID},
	})

	return WebhookResult{
		Action:           "settled",
		InvoiceID:        settlement.Invoice.ID,
		AlreadyProcessed: false,
	}, nil
}

func parseMidtransTime(values ...string) time.Time {
	layouts := []string{"2006-01-02 15:04:05", time.RFC3339}
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, raw); err == nil {
				return t
			}
		}
	}
	return time.Now()
}
