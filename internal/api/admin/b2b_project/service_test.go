package b2bproject

import (
	"testing"
	"time"

	"skripsi-be/internal/models/entities"
)

func TestBuildB2BMilestoneInvoiceWithAndWithoutCustomer(t *testing.T) {
	due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	issued := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	milestone := &entities.B2BProjectMilestone{
		ID:            "ms-1",
		ProjectID:     "proj-1",
		Name:          "DP 30%",
		Amount:        15000000,
		DueDate:       &due,
		InvoiceNumber: "INV/B2B-001/12345",
	}

	// Pure B2B without retail CustomerID
	pureProject := &entities.B2BProject{
		ID:   "proj-1",
		Code: "B2B-001",
	}
	inv, item := buildB2BMilestoneInvoice(pureProject, milestone, issued)
	if inv.ID == "" || inv.Link != "/invoice/"+inv.ID {
		t.Fatalf("expected valid invoice ID and link, got id=%q link=%q", inv.ID, inv.Link)
	}
	if inv.CustomerID != nil {
		t.Fatalf("expected nil CustomerID for pure B2B project, got %v", *inv.CustomerID)
	}
	if inv.ProjectID == nil || *inv.ProjectID != "proj-1" {
		t.Fatalf("expected ProjectID proj-1, got %v", inv.ProjectID)
	}
	if inv.Status != entities.InvoiceStatusUnpaid || inv.Amount != 15000000 {
		t.Fatalf("unexpected invoice status/amount: %s / %d", inv.Status, inv.Amount)
	}
	if item.InvoiceID != inv.ID || item.Total != 15000000 || item.Qty != 1 {
		t.Fatalf("unexpected invoice item: %#v", item)
	}

	// B2B linked to retail CustomerID
	linkedProject := &entities.B2BProject{
		ID:         "proj-2",
		Code:       "B2B-002",
		CustomerID: "cust-99",
	}
	inv2, _ := buildB2BMilestoneInvoice(linkedProject, milestone, issued)
	if inv2.CustomerID == nil || *inv2.CustomerID != "cust-99" {
		t.Fatalf("expected CustomerID cust-99, got %v", inv2.CustomerID)
	}

	// Preset milestone without DueDate must default to issuedAt + 14 days
	noDueMilestone := &entities.B2BProjectMilestone{
		ID:            "ms-2",
		ProjectID:     "proj-1",
		Name:          "DP 50%",
		Amount:        5000000,
		DueDate:       nil,
		InvoiceNumber: "INV/B2B-001/99999",
	}
	inv3, _ := buildB2BMilestoneInvoice(pureProject, noDueMilestone, issued)
	if inv3.DueDate == nil {
		t.Fatalf("expected non-nil DueDate fallback when milestone DueDate is nil")
	}
	expectedDue := issued.AddDate(0, 0, 14)
	if !inv3.DueDate.Equal(expectedDue) {
		t.Fatalf("expected DueDate %s, got %s", expectedDue, *inv3.DueDate)
	}
}
