package audit

import (
	"errors"
	"testing"

	"skripsi-be/internal/models/entities"
)

func TestAuditLogEntityIsAppendOnly(t *testing.T) {
	entry := &entities.AuditLog{
		Action:   ActionUpdate,
		Entity:   EntityInvoice,
		RecordID: "inv-001",
	}

	if err := entry.BeforeCreate(nil); err != nil {
		t.Fatalf("BeforeCreate returned unexpected error: %v", err)
	}
	if entry.ID == "" {
		t.Fatal("BeforeCreate should populate UUID")
	}
	if entry.CreatedAt.IsZero() {
		t.Fatal("BeforeCreate should populate CreatedAt")
	}

	if err := entry.BeforeUpdate(nil); !errors.Is(err, entities.ErrAuditLogImmutable) {
		t.Fatalf("BeforeUpdate = %v, want ErrAuditLogImmutable", err)
	}
	if err := entry.BeforeDelete(nil); !errors.Is(err, entities.ErrAuditLogImmutable) {
		t.Fatalf("BeforeDelete = %v, want ErrAuditLogImmutable", err)
	}
}

func TestMarshalSnapshot(t *testing.T) {
	if got := MarshalSnapshot(nil); got != nil {
		t.Fatalf("MarshalSnapshot(nil) = %v, want nil", *got)
	}
	if got := MarshalSnapshot("   "); got != nil {
		t.Fatalf("MarshalSnapshot(empty) = %v, want nil", *got)
	}

	snap := MarshalSnapshot(map[string]any{"status": "paid", "amount": 150000})
	if snap == nil || *snap == "" {
		t.Fatal("MarshalSnapshot(map) should return JSON string")
	}

	if err := Record(nil, Entry{Action: ActionCreate, Entity: EntityInvoice}); err != nil {
		t.Fatalf("Record(nil db) should be safe no-op, got: %v", err)
	}
}
