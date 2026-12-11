package isolation

import (
	"testing"
	"time"

	"skripsi-be/internal/models/entities"
)

func TestIsOverduePastGrace(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	dueToday := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if overdue, _ := IsOverduePastGrace(&dueToday, now, 3); overdue {
		t.Fatalf("invoice due today must not exceed 3-day grace period")
	}

	dueTwoDaysAgo := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if overdue, _ := IsOverduePastGrace(&dueTwoDaysAgo, now, 3); overdue {
		t.Fatalf("invoice 2 days past due must still be inside 3-day grace period")
	}

	dueFourDaysAgo := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	overdue, days := IsOverduePastGrace(&dueFourDaysAgo, now, 3)
	if !overdue || days != 4 {
		t.Fatalf("expected overdue=true days=4, got overdue=%v days=%d", overdue, days)
	}
}

func TestBuildTargetsForCustomerMergesMultiServiceEndpoints(t *testing.T) {
	ip1, mac1, ppp1 := "10.3.2.10", "aa:bb:cc:dd:ee:01", "user-rumah"
	ip2 := "10.3.2.11"
	svcs := []entities.CustomerService{
		{IPAddress: &ip1, MACAddress: &mac1, UserLogin: &ppp1, UserStatus: "Active"},
		{IPAddress: &ip2, UserStatus: "Inactive"}, // inactive skipped
	}
	devIP := "10.3.2.12"
	devs := []entities.NetworkDevice{{IPStatic: &devIP}}

	cfg := Config{AddressList: "ISOLIR", PPPProfile: "ISOLIR"}
	targets := buildTargetsForCustomer(cfg, "cust-1", svcs, devs)
	if len(targets) != 2 {
		t.Fatalf("expected 2 merged targets (active service + device IP), got %d", len(targets))
	}
	if targets[0].AddressList != "ISOLIR" || targets[0].PPPProfile != "ISOLIR" {
		t.Fatalf("unexpected Walled Garden config on target: %#v", targets[0])
	}
}

func TestIsCustomerAlreadySuspended(t *testing.T) {
	tests := []struct {
		name     string
		services []entities.CustomerService
		want     bool
	}{
		{name: "empty services", services: nil, want: false},
		{name: "all active", services: []entities.CustomerService{{UserStatus: "Active"}}, want: false},
		{name: "mixed active and suspended", services: []entities.CustomerService{{UserStatus: "Active"}, {UserStatus: "Suspended"}}, want: false},
		{name: "all suspended", services: []entities.CustomerService{{UserStatus: "Suspended"}}, want: true},
		{name: "suspended plus inactive", services: []entities.CustomerService{{UserStatus: "Suspended"}, {UserStatus: "Inactive"}}, want: true},
		{name: "all inactive", services: []entities.CustomerService{{UserStatus: "Inactive"}}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isCustomerAlreadySuspended(tc.services); got != tc.want {
				t.Fatalf("isCustomerAlreadySuspended() = %v, want %v", got, tc.want)
			}
		})
	}
}
