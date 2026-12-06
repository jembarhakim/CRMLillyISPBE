package moota

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"skripsi-be/internal/models/entities"

	"gorm.io/gorm"
)

type fakeMootaRepo struct {
	seenMutations map[string]bool
	txCreated     int
}

func (f *fakeMootaRepo) DB() *gorm.DB { return nil }
func (f *fakeMootaRepo) FindWebhookMootaRepository() ([]entities.Areas, error) {
	return nil, nil
}
func (f *fakeMootaRepo) CreateWebhookMootaRepository(CreateWebhookMootaRequest) (entities.Areas, error) {
	return entities.Areas{}, nil
}
func (f *fakeMootaRepo) FindByIdWebhookMootaRepository(IdWebhookMootaRequest) (entities.Areas, error) {
	return entities.Areas{}, nil
}
func (f *fakeMootaRepo) UpdateWebhookMootaRepository(UpdateWebhookMootaRequest) (entities.Areas, error) {
	return entities.Areas{}, nil
}
func (f *fakeMootaRepo) DeleteWebhookMootaRepository(IdWebhookMootaRequest) (entities.Areas, error) {
	return entities.Areas{}, nil
}

func (f *fakeMootaRepo) ReconcileMutation(m CreateWebhookMootaRequest) (MutationReconcileResult, error) {
	if f.seenMutations == nil {
		f.seenMutations = map[string]bool{}
	}
	if f.seenMutations[m.Mutation_id] {
		return MutationReconcileResult{AlreadyProcessed: true}, nil
	}
	if m.Description == "unknown transfer" {
		return MutationReconcileResult{Matched: false}, nil
	}
	f.seenMutations[m.Mutation_id] = true
	f.txCreated++
	return MutationReconcileResult{
		Invoice:     entities.Invoice{ID: "inv-moota-1", Amount: m.Amount, Status: entities.InvoiceStatusPaid},
		Transaction: entities.Transaction{ID: "trx-moota-1", Amount: m.Amount},
		Matched:     true,
	}, nil
}

func TestVerifyMootaSignature(t *testing.T) {
	secret := "moota-secret-123"
	raw := []byte(`[{"mutation_id":"m-1","amount":150000,"type":"CR"}]`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(raw)
	sig := hex.EncodeToString(mac.Sum(nil))

	if !VerifyMootaSignature(raw, sig, nil, secret) {
		t.Fatal("valid HMAC signature should pass")
	}
	if VerifyMootaSignature(raw, "invalid", nil, secret) {
		t.Fatal("invalid HMAC signature should fail")
	}
	if !VerifyMootaSignature(raw, "", []CreateWebhookMootaRequest{{Token: secret}}, secret) {
		t.Fatal("matching payload token should pass")
	}
}

func TestMootaReconcileIdempotencyAndHooks(t *testing.T) {
	repo := &fakeMootaRepo{}
	hookCalls := 0
	svc := WebhookMootaServiceStruct{
		repository: repo,
		onInvoicePaid: func(_ *gorm.DB, _ entities.Invoice) {
			hookCalls++
		},
	}

	batch := []CreateWebhookMootaRequest{
		{Mutation_id: "mut-1", Amount: 150000, Type: "CR", Description: "Bayar INV"},
		{Mutation_id: "mut-2", Amount: 50000, Type: "DB", Description: "Biaya admin bank"},
		{Mutation_id: "mut-3", Amount: 99000, Type: "CR", Description: "unknown transfer"},
	}

	summary1, err := svc.CreateWebhookMootaService(batch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary1.Processed != 1 || summary1.Unmatched != 1 || summary1.SkippedDuplicate != 0 {
		t.Fatalf("unexpected summary1: %+v", summary1)
	}
	if hookCalls != 1 || repo.txCreated != 1 {
		t.Fatalf("expected 1 hook and 1 tx, got hook=%d tx=%d", hookCalls, repo.txCreated)
	}

	// Re-sending same mutation mut-1 must skip duplicate.
	summary2, err := svc.CreateWebhookMootaService([]CreateWebhookMootaRequest{batch[0]})
	if err != nil {
		t.Fatalf("unexpected error on duplicate: %v", err)
	}
	if summary2.SkippedDuplicate != 1 || summary2.Processed != 0 || hookCalls != 1 {
		t.Fatalf("expected duplicate skipped without extra hook; summary=%+v hooks=%d", summary2, hookCalls)
	}
}
