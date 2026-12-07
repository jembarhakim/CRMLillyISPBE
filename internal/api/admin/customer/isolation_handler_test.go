package customer

import "testing"

func TestValidateCustomerIsolationRequest(t *testing.T) {
	action, reason, errMsg := validateCustomerIsolationRequest(customerIsolationRequest{
		Action: " isolate ",
		Reason: "Tunggakan 2 bulan",
	})
	if errMsg != "" || action != "isolate" || reason != "Tunggakan 2 bulan" {
		t.Fatalf("expected valid isolate, got action=%q reason=%q err=%q", action, reason, errMsg)
	}

	action, reason, errMsg = validateCustomerIsolationRequest(customerIsolationRequest{
		Action: "RESTORE",
		Reason: "Sudah bayar lunas",
	})
	if errMsg != "" || action != "restore" || reason != "Sudah bayar lunas" {
		t.Fatalf("expected valid restore, got action=%q reason=%q err=%q", action, reason, errMsg)
	}

	if _, _, errMsg := validateCustomerIsolationRequest(customerIsolationRequest{Action: "block", Reason: "alasan"}); errMsg == "" {
		t.Fatalf("expected invalid action error")
	}
	if _, _, errMsg := validateCustomerIsolationRequest(customerIsolationRequest{Action: "isolate", Reason: "ab"}); errMsg == "" {
		t.Fatalf("expected short reason validation error")
	}
}
