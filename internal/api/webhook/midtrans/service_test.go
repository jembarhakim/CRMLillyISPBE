package midtrans

import (
	"bytes"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"skripsi-be/internal/models/entities"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func signMidtrans(orderID, statusCode, grossAmount, serverKey string) string {
	sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	return hex.EncodeToString(sum[:])
}

type fakeMidtransRepo struct {
	paidByOrder map[string]bool
	txCount     int
	attemptStat map[string]string
}

func (f *fakeMidtransRepo) DB() *gorm.DB { return nil }

func (f *fakeMidtransRepo) FindWebhookMidtransRepository() ([]entities.Areas, error) {
	return nil, nil
}

func (f *fakeMidtransRepo) SettleMidtransPayment(orderID, transactionStatus, paymentType string, amount int64, paidAt time.Time) (SettlementResult, error) {
	if f.paidByOrder == nil {
		f.paidByOrder = map[string]bool{}
	}
	inv := entities.Invoice{ID: orderID, Amount: amount, Status: entities.InvoiceStatusPaid, PaidAt: &paidAt}
	if f.paidByOrder[orderID] {
		return SettlementResult{Invoice: inv, PreviousStatus: entities.InvoiceStatusPaid, AlreadyProcessed: true}, nil
	}
	f.paidByOrder[orderID] = true
	f.txCount++
	return SettlementResult{
		Invoice:          inv,
		Transaction:      entities.Transaction{ID: "trx-1", InvoiceID: orderID, Amount: amount},
		PreviousStatus:   entities.InvoiceStatusUnpaid,
		AlreadyProcessed: false,
	}, nil
}

func (f *fakeMidtransRepo) UpdatePaymentAttemptStatus(orderID, status string) error {
	if f.attemptStat == nil {
		f.attemptStat = map[string]string{}
	}
	f.attemptStat[orderID] = status
	return nil
}

func TestVerifyMidtransSignature(t *testing.T) {
	key := "SB-Mid-server-secret"
	sig := signMidtrans("inv-100", "200", "150000.00", key)

	if !VerifyMidtransSignature("inv-100", "200", "150000.00", sig, key) {
		t.Fatal("expected valid SHA-512 signature to pass")
	}
	if VerifyMidtransSignature("inv-100", "200", "150000.00", "bad-signature", key) {
		t.Fatal("expected invalid signature to fail")
	}
	if VerifyMidtransSignature("inv-100", "200", "999999.00", sig, key) {
		t.Fatal("expected tampered gross_amount to fail signature verification")
	}
}

func TestMidtransWebhookIdempotencyAndAutoUnisolate(t *testing.T) {
	repo := &fakeMidtransRepo{}
	paidHookCalls := 0
	svc := WebhookMidtransServiceStruct{
		repository: repo,
		serverKey:  "test-server-key",
		onInvoicePaid: func(_ *gorm.DB, invoice entities.Invoice) {
			paidHookCalls++
		},
	}

	payload := MidtransNotification{
		OrderID:           "va-order-1",
		StatusCode:        "200",
		GrossAmount:       "200000.00",
		TransactionStatus: "settlement",
		PaymentType:       "bank_transfer",
		SignatureKey:      signMidtrans("va-order-1", "200", "200000.00", "test-server-key"),
	}

	res1, err := svc.ReceivedWebhookMidtransService(&payload)
	if err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}
	if res1.AlreadyProcessed || res1.Action != "settled" {
		t.Fatalf("unexpected first result: %+v", res1)
	}
	if repo.txCount != 1 || paidHookCalls != 1 {
		t.Fatalf("expected 1 tx and 1 paidHook call, got tx=%d hook=%d", repo.txCount, paidHookCalls)
	}

	// Duplicate callback must be idempotent: no second transaction, no second unisolate call.
	res2, err := svc.ReceivedWebhookMidtransService(&payload)
	if err != nil {
		t.Fatalf("second settlement failed: %v", err)
	}
	if !res2.AlreadyProcessed || res2.Action != "already_processed" {
		t.Fatalf("expected idempotent result on second callback, got %+v", res2)
	}
	if repo.txCount != 1 || paidHookCalls != 1 {
		t.Fatalf("idempotency broken: tx=%d hook=%d", repo.txCount, paidHookCalls)
	}
}

func TestMidtransWebhookHandlerHTTPStatuses(t *testing.T) {
	repo := &fakeMidtransRepo{}
	svc := WebhookMidtransServiceStruct{
		repository:    repo,
		serverKey:     "http-test-key",
		onInvoicePaid: func(_ *gorm.DB, _ entities.Invoice) {},
	}
	handler := NewWebhookMidtransHandler(svc)
	app := fiber.New()
	app.Post("/webhook/midtrans", handler.ReceivedWebhookMidtransHandler)

	// 1. Invalid signature -> 401
	badBody, _ := json.Marshal(MidtransNotification{
		OrderID:           "inv-1",
		StatusCode:        "200",
		GrossAmount:       "100000.00",
		TransactionStatus: "settlement",
		SignatureKey:      "tampered",
	})
	req := httptest.NewRequest(http.MethodPost, "/webhook/midtrans", bytes.NewReader(badBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid signature status = %d, want 401", resp.StatusCode)
	}

	// 2. Pending notification -> 200 ignored, no settlement
	pendingSig := signMidtrans("inv-2", "201", "100000.00", "http-test-key")
	pendingBody, _ := json.Marshal(MidtransNotification{
		OrderID:           "inv-2",
		StatusCode:        "201",
		GrossAmount:       "100000.00",
		TransactionStatus: "pending",
		SignatureKey:      pendingSig,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/webhook/midtrans", bytes.NewReader(pendingBody))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := app.Test(req2)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp2.StatusCode != http.StatusOK || repo.txCount != 0 {
		t.Fatalf("pending should return 200 without settling; status=%d tx=%d", resp2.StatusCode, repo.txCount)
	}

	// 3. Missing server key -> 500
	svcNoKey := WebhookMidtransServiceStruct{repository: repo}
	if _, err := svcNoKey.ReceivedWebhookMidtransService(&MidtransNotification{
		OrderID: "inv-3", StatusCode: "200", GrossAmount: "100000.00", SignatureKey: "abc",
	}); !errors.Is(err, ErrMisconfigured) {
		t.Fatalf("expected ErrMisconfigured when MIDTRANS_SERVER_KEY is empty, got %v", err)
	}
}
