package customer

import (
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestNormalizeCustomerServiceStatus(t *testing.T) {
	cases := []struct {
		input string
		want  string
		ok    bool
	}{
		{"active", "Active", true},
		{" ACTIVE ", "Active", true},
		{"inactive", "Inactive", true},
		{"Suspended", "Suspended", true},
		{"pending", "Pending", true},
		{"unknown", "", false},
		{"", "", false},
	}

	for _, tc := range cases {
		got, ok := normalizeCustomerServiceStatus(tc.input)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("normalizeCustomerServiceStatus(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSanitizeCustomerServiceForAuditRedactsPassword(t *testing.T) {
	secret := "pppoe-secret-123"
	label := "Cabang Utama"
	svc := entities.CustomerService{
		ID:           "svc-1",
		CustomerID:   "cust-1",
		ServiceLabel: &label,
		Password:     &secret,
		UserStatus:   "Active",
	}

	sanitized := sanitizeCustomerServiceForAudit(svc)
	if _, exists := sanitized["password"]; exists {
		t.Fatalf("expected password key to be redacted from audit payload: %#v", sanitized)
	}
	if hasPwd, ok := sanitized["has_password"].(bool); !ok || !hasPwd {
		t.Fatalf("expected has_password=true, got %#v", sanitized["has_password"])
	}
}
