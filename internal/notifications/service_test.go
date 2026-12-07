package notifications

import (
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestRenderReplacesKnownVariablesAndKeepsUnknownOnes(t *testing.T) {
	message := Render("Halo {{ nama_pelanggan }}, invoice {{no_invoice}} {{unknown}}", map[string]any{
		"nama_pelanggan": "Dymas",
		"no_invoice":     "INV-001",
	})
	expected := "Halo Dymas, invoice INV-001 {{unknown}}"
	if message != expected {
		t.Fatalf("Render() = %q, want %q", message, expected)
	}
}

func TestFormatIDR(t *testing.T) {
	if got := formatIDR(1234567); got != "Rp1.234.567" {
		t.Fatalf("formatIDR() = %q", got)
	}
}

func TestInvoicePaymentLinkUsesInvoiceIDForInternalRoutes(t *testing.T) {
	t.Setenv("APP_BASE_URL", "https://crm.example.com/")

	got := invoicePaymentLink(entities.Invoice{
		ID:   "invoice-id",
		Link: "/invoice/recurring-id",
	})
	want := "https://crm.example.com/invoice/invoice-id"
	if got != want {
		t.Fatalf("invoicePaymentLink() = %q, want %q", got, want)
	}
}

func TestInvoicePaymentLinkFallsBackWhenLinkIsEmpty(t *testing.T) {
	t.Setenv("APP_BASE_URL", "")

	got := invoicePaymentLink(entities.Invoice{ID: "invoice-id"})
	want := "/invoice/invoice-id"
	if got != want {
		t.Fatalf("invoicePaymentLink() = %q, want %q", got, want)
	}
}

func TestPaymentConfirmedServiceActiveTemplateExistsAndRenders(t *testing.T) {
	var found *entities.NotificationTemplate
	for _, tpl := range DefaultTemplates() {
		if tpl.Key == "payment_confirmed_service_active" {
			copyTpl := tpl
			found = &copyTpl
			break
		}
	}
	if found == nil {
		t.Fatal("payment_confirmed_service_active template missing from DefaultTemplates()")
	}
	rendered := Render(found.Body, map[string]any{
		"nama_pelanggan": "Budi",
		"no_invoice":     "INV-123",
		"total_tagihan":  "Rp150.000",
	})
	want := "Halo Budi, pembayaran tagihan INV-123 sebesar Rp150.000 telah kami terima. Layanan internet Anda telah aktif kembali. Terima kasih."
	if rendered != want {
		t.Fatalf("rendered = %q, want %q", rendered, want)
	}
}

func TestTahap2NotificationTemplatesAndEvaluationLink(t *testing.T) {
	t.Setenv("PUBLIC_APP_URL", "http://crm.example.com")
	if got, want := evaluationLinkForTicket(42), "http://crm.example.com/customer/tickets?ticket=42&feedback=1"; got != want {
		t.Fatalf("evaluationLinkForTicket = %q, want %q", got, want)
	}

	templates := DefaultTemplates()
	byKey := make(map[string]string, len(templates))
	for _, tpl := range templates {
		byKey[tpl.Key] = tpl.Body
	}
	for _, key := range []string{"work_order_otw", "psb_scheduled", "psb_completed"} {
		if body, ok := byKey[key]; !ok || body == "" {
			t.Fatalf("expected non-empty default template for %q", key)
		}
	}
	otw := Render(byKey["work_order_otw"], map[string]any{
		"nama_pelanggan": "Ani",
		"nama_teknisi":   "Dodi",
		"no_tiket":       99,
	})
	if otw == "" || otw == byKey["work_order_otw"] {
		t.Fatalf("unexpected OTW rendered body: %q", otw)
	}
}
