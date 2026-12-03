package authapi

import (
	"strings"
	"testing"
)

func TestValidateCustomerPassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{name: "minimum length", password: "Abcd1234"},
		{name: "too short", password: "Abcd123", wantErr: true},
		{name: "bcrypt byte limit", password: strings.Repeat("a", 73), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateCustomerPassword(test.password)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateCustomerPassword() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
