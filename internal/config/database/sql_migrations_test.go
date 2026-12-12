package database

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type mockSQLMigrationStore struct {
	ensured     bool
	applied     map[string]string
	executed    []string
	statements  map[string][]string
	failOnFile  string
	failErr     error
	recordCalls int
}

func newMockSQLMigrationStore() *mockSQLMigrationStore {
	return &mockSQLMigrationStore{
		applied:    make(map[string]string),
		statements: make(map[string][]string),
	}
}

func (m *mockSQLMigrationStore) EnsureSchemaMigrationsTable() error {
	m.ensured = true
	return nil
}

func (m *mockSQLMigrationStore) GetAppliedChecksums() (map[string]string, error) {
	out := make(map[string]string, len(m.applied))
	for k, v := range m.applied {
		out[k] = v
	}
	return out, nil
}

func (m *mockSQLMigrationStore) ExecMigrationFile(version string, stmts []string) error {
	if m.failOnFile == version && m.failErr != nil {
		return m.failErr
	}
	m.executed = append(m.executed, version)
	m.statements[version] = append([]string(nil), stmts...)
	return nil
}

func (m *mockSQLMigrationStore) RecordApplied(version, checksum string) error {
	m.applied[version] = checksum
	m.recordCalls++
	return nil
}

func TestSplitSQLStatements(t *testing.T) {
	script := `
-- Leading comment with semicolon; should be ignored
# Hash comment; also ignored
/* Block comment ; ignored */
CREATE TABLE IF NOT EXISTS sample (
    id INT PRIMARY KEY,
    note VARCHAR(64) DEFAULT 'a;b;c'
);
SET @sql := 'ALTER TABLE invoices ADD COLUMN paid_at DATETIME(3) NULL';
PREPARE p1 FROM @sql;
EXECUTE p1;
DEALLOCATE PREPARE p1;
-- Trailing comment only
`
	stmts := splitSQLStatements(script)
	if len(stmts) != 5 {
		t.Fatalf("expected 5 statements, got %d: %#v", len(stmts), stmts)
	}
	if !strings.Contains(stmts[0], "'a;b;c'") {
		t.Fatalf("expected quoted semicolon preserved in statement 0, got: %s", stmts[0])
	}
	if !strings.HasPrefix(stmts[1], "SET @sql") || !strings.HasPrefix(stmts[4], "DEALLOCATE PREPARE p1") {
		t.Fatalf("unexpected PREPARE sequence statements: %#v", stmts[1:])
	}
}

func TestEmbeddedSQLMigrationsLoadAndParse(t *testing.T) {
	entries, err := fs.ReadDir(embeddedSQLMigrations, "sqlmigrations")
	if err != nil {
		t.Fatalf("failed to read embedded sqlmigrations: %v", err)
	}

	found0001 := false
	found0002 := false
	found0003 := false
	found0004 := false
	found0005 := false
	found0006 := false
	found0007 := false
	found0008 := false
	for _, entry := range entries {
		if entry.Name() == "0001_tahap1_audit_and_payment_refs.sql" {
			found0001 = true
		}
		if entry.Name() == "0002_tahap2_quick_wins.sql" {
			found0002 = true
		}
		if entry.Name() == "0003_tahap3_foundation_and_automation.sql" {
			found0003 = true
		}
		if entry.Name() == "0004_tahap4_work_order_and_inventory.sql" {
			found0004 = true
		}
		if entry.Name() == "0005_tahap4_e2e_hotfixes.sql" {
			found0005 = true
		}
		if entry.Name() == "0006_deep_e2e_hotfixes.sql" {
			found0006 = true
		}
		if entry.Name() == "0007_tahap5_gis_monitoring_and_warroom.sql" {
			found0007 = true
		}
		if entry.Name() == "0008_tahap6_backlog_advanced.sql" {
			found0008 = true
		}
		if !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		data, err := fs.ReadFile(embeddedSQLMigrations, "sqlmigrations/"+entry.Name())
		if err != nil {
			t.Fatalf("failed to read %s: %v", entry.Name(), err)
		}
		upper := strings.ToUpper(string(data))
		if strings.Contains(upper, "ADD COLUMN IF NOT EXISTS") || strings.Contains(upper, "ADD INDEX IF NOT EXISTS") {
			t.Fatalf("%s uses MariaDB-only IF NOT EXISTS DDL which fails on MySQL 5.7/8.0", entry.Name())
		}
		stmts := splitSQLStatements(string(data))
		if len(stmts) == 0 {
			t.Fatalf("%s parsed into zero executable SQL statements", entry.Name())
		}
	}

	if !found0001 {
		t.Fatalf("expected 0001_tahap1_audit_and_payment_refs.sql in embedded sqlmigrations")
	}
	if !found0002 {
		t.Fatalf("expected 0002_tahap2_quick_wins.sql in embedded sqlmigrations")
	}
	if !found0003 {
		t.Fatalf("expected 0003_tahap3_foundation_and_automation.sql in embedded sqlmigrations")
	}
	if !found0004 {
		t.Fatalf("expected 0004_tahap4_work_order_and_inventory.sql in embedded sqlmigrations")
	}
	if !found0005 {
		t.Fatalf("expected 0005_tahap4_e2e_hotfixes.sql in embedded sqlmigrations")
	}
	if !found0006 {
		t.Fatalf("expected 0006_deep_e2e_hotfixes.sql in embedded sqlmigrations")
	}
	if !found0007 {
		t.Fatalf("expected 0007_tahap5_gis_monitoring_and_warroom.sql in embedded sqlmigrations")
	}
	if !found0008 {
		t.Fatalf("expected 0008_tahap6_backlog_advanced.sql in embedded sqlmigrations")
	}
}

func TestRunSQLMigrationsIdempotencyAndFailureStop(t *testing.T) {
	mockFS := fstest.MapFS{
		"sqlmigrations/0002_second.sql": &fstest.MapFile{
			Data: []byte("ALTER TABLE foo ADD COLUMN bar INT;\n"),
		},
		"sqlmigrations/0001_first.sql": &fstest.MapFile{
			Data: []byte("CREATE TABLE IF NOT EXISTS foo (id INT);\n"),
		},
		"sqlmigrations/README.md": &fstest.MapFile{
			Data: []byte("# ignore non-sql files\n"),
		},
	}

	store := newMockSQLMigrationStore()
	applied, skipped, err := runSQLMigrationsFromFS(mockFS, "sqlmigrations", store)
	if err != nil {
		t.Fatalf("first run unexpected error: %v", err)
	}
	if !store.ensured {
		t.Fatalf("expected EnsureSchemaMigrationsTable to be called")
	}
	if applied != 2 || skipped != 0 {
		t.Fatalf("expected applied=2 skipped=0, got applied=%d skipped=%d", applied, skipped)
	}
	if len(store.executed) != 2 || store.executed[0] != "0001_first.sql" || store.executed[1] != "0002_second.sql" {
		t.Fatalf("expected lexicographical order [0001_first.sql 0002_second.sql], got %#v", store.executed)
	}

	// Second run must skip both without re-executing.
	store.executed = nil
	applied, skipped, err = runSQLMigrationsFromFS(mockFS, "sqlmigrations", store)
	if err != nil {
		t.Fatalf("second run unexpected error: %v", err)
	}
	if applied != 0 || skipped != 2 {
		t.Fatalf("expected applied=0 skipped=2 on second run, got applied=%d skipped=%d", applied, skipped)
	}
	if len(store.executed) != 0 {
		t.Fatalf("expected no SQL execution on idempotent second run, executed=%#v", store.executed)
	}

	// Failure on pending migration stops immediately and does not record failed version.
	failingStore := newMockSQLMigrationStore()
	failingStore.failOnFile = "0002_second.sql"
	failingStore.failErr = errors.New("syntax error")
	applied, skipped, err = runSQLMigrationsFromFS(mockFS, "sqlmigrations", failingStore)
	if err == nil {
		t.Fatalf("expected error when 0002_second.sql fails")
	}
	if applied != 1 || skipped != 0 {
		t.Fatalf("expected applied=1 skipped=0 before failure, got applied=%d skipped=%d", applied, skipped)
	}
	if _, recorded := failingStore.applied["0002_second.sql"]; recorded {
		t.Fatalf("failed migration 0002_second.sql must not be recorded in schema_migrations")
	}
}
