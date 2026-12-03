package entities

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCustomerPasswordFieldsAreNotSerialized(t *testing.T) {
	customer := Customer{
		Password:           "$2a$10$hashed-password",
		MustChangePassword: true,
	}

	encoded, err := json.Marshal(customer)
	if err != nil {
		t.Fatalf("marshal customer: %v", err)
	}

	if strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "hashed-password") {
		t.Fatalf("customer JSON leaked password fields: %s", encoded)
	}
}
