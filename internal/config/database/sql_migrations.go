package database

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"path"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

//go:embed sqlmigrations/*.sql
var embeddedSQLMigrations embed.FS

type schemaMigrationRecord struct {
	Version   string    `gorm:"column:version;type:varchar(191);primaryKey"`
	Checksum  string    `gorm:"column:checksum;type:varchar(64);not null"`
	AppliedAt time.Time `gorm:"column:applied_at;type:datetime(3);not null"`
}

func (schemaMigrationRecord) TableName() string {
	return "schema_migrations"
}

type sqlMigrationStore interface {
	EnsureSchemaMigrationsTable() error
	GetAppliedChecksums() (map[string]string, error)
	ExecMigrationFile(version string, statements []string) error
	RecordApplied(version, checksum string) error
}

type gormSQLMigrationStore struct {
	db *gorm.DB
}

func (s *gormSQLMigrationStore) EnsureSchemaMigrationsTable() error {
	return s.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(191) NOT NULL,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
			PRIMARY KEY (version)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`).Error
}

func (s *gormSQLMigrationStore) GetAppliedChecksums() (map[string]string, error) {
	var records []schemaMigrationRecord
	if err := s.db.Find(&records).Error; err != nil {
		return nil, err
	}
	applied := make(map[string]string, len(records))
	for _, r := range records {
		applied[r.Version] = r.Checksum
	}
	return applied, nil
}

func (s *gormSQLMigrationStore) ExecMigrationFile(version string, statements []string) error {
	// Pin all statements of a migration file to a single physical DB connection
	// so session variables (@stmt) and PREPARE/EXECUTE share the same session.
	return s.db.Connection(func(conn *gorm.DB) error {
		for idx, stmt := range statements {
			if err := conn.Exec(stmt).Error; err != nil {
				return fmt.Errorf("migration %s statement #%d failed: %w", version, idx+1, err)
			}
		}
		return nil
	})
}

func (s *gormSQLMigrationStore) RecordApplied(version, checksum string) error {
	rec := schemaMigrationRecord{
		Version:   version,
		Checksum:  checksum,
		AppliedAt: time.Now(),
	}
	return s.db.Create(&rec).Error
}

// RunEmbeddedSQLMigrations executes any pending versioned *.sql migrations embedded in the binary.
func RunEmbeddedSQLMigrations(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}
	store := &gormSQLMigrationStore{db: db}
	applied, skipped, err := runSQLMigrationsFromFS(embeddedSQLMigrations, "sqlmigrations", store)
	if err != nil {
		return err
	}
	log.Printf("[migration] Embedded SQL migrations complete (applied=%d, skipped=%d)", applied, skipped)
	return nil
}

func runSQLMigrationsFromFS(fsys fs.FS, dir string, store sqlMigrationStore) (applied int, skipped int, err error) {
	if err := store.EnsureSchemaMigrationsTable(); err != nil {
		return 0, 0, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	appliedMap, err := store.GetAppliedChecksums()
	if err != nil {
		return 0, 0, fmt.Errorf("read applied migrations: %w", err)
	}

	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return 0, 0, fmt.Errorf("read migration directory %s: %w", dir, err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)

	for _, name := range files {
		rawBytes, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return applied, skipped, fmt.Errorf("read migration %s: %w", name, err)
		}

		sum := sha256.Sum256(rawBytes)
		checksum := hex.EncodeToString(sum[:])

		if prevChecksum, ok := appliedMap[name]; ok {
			if prevChecksum != checksum {
				log.Printf("[migration] WARNING: %s checksum changed since applied (recorded=%s, current=%s); skipping re-run", name, prevChecksum, checksum)
			}
			skipped++
			continue
		}

		statements := splitSQLStatements(string(rawBytes))
		log.Printf("[migration] Applying %s (%d statements)...", name, len(statements))
		if len(statements) > 0 {
			if err := store.ExecMigrationFile(name, statements); err != nil {
				return applied, skipped, err
			}
		}
		if err := store.RecordApplied(name, checksum); err != nil {
			return applied, skipped, fmt.Errorf("record applied migration %s: %w", name, err)
		}
		log.Printf("[migration] Applied %s", name)
		applied++
	}

	return applied, skipped, nil
}

// splitSQLStatements splits raw SQL script text into executable statements,
// stripping comments outside literals and respecting quoted strings & backticks.
func splitSQLStatements(sqlText string) []string {
	var statements []string
	var buf strings.Builder

	inSingle := false
	inDouble := false
	inBacktick := false
	inLineComment := false
	inBlockComment := false

	n := len(sqlText)
	for i := 0; i < n; i++ {
		ch := sqlText[i]

		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				buf.WriteByte('\n')
			}
			continue
		}

		if inBlockComment {
			if ch == '*' && i+1 < n && sqlText[i+1] == '/' {
				inBlockComment = false
				buf.WriteByte(' ')
				i++
			}
			continue
		}

		if inSingle {
			buf.WriteByte(ch)
			if ch == '\\' && i+1 < n {
				i++
				buf.WriteByte(sqlText[i])
				continue
			}
			if ch == '\'' {
				if i+1 < n && sqlText[i+1] == '\'' {
					i++
					buf.WriteByte(sqlText[i])
				} else {
					inSingle = false
				}
			}
			continue
		}

		if inDouble {
			buf.WriteByte(ch)
			if ch == '\\' && i+1 < n {
				i++
				buf.WriteByte(sqlText[i])
				continue
			}
			if ch == '"' {
				if i+1 < n && sqlText[i+1] == '"' {
					i++
					buf.WriteByte(sqlText[i])
				} else {
					inDouble = false
				}
			}
			continue
		}

		if inBacktick {
			buf.WriteByte(ch)
			if ch == '`' {
				if i+1 < n && sqlText[i+1] == '`' {
					i++
					buf.WriteByte(sqlText[i])
				} else {
					inBacktick = false
				}
			}
			continue
		}

		// Outside any quote or comment: check for comment starts.
		if ch == '-' && i+1 < n && sqlText[i+1] == '-' {
			// MySQL treats -- followed by space, tab, CR, LF, or EOF as line comment.
			if i+2 == n || sqlText[i+2] == ' ' || sqlText[i+2] == '\t' || sqlText[i+2] == '\r' || sqlText[i+2] == '\n' {
				inLineComment = true
				i++
				continue
			}
		}
		if ch == '#' {
			inLineComment = true
			continue
		}
		if ch == '/' && i+1 < n && sqlText[i+1] == '*' {
			inBlockComment = true
			i++
			continue
		}

		switch ch {
		case '\'':
			inSingle = true
			buf.WriteByte(ch)
		case '"':
			inDouble = true
			buf.WriteByte(ch)
		case '`':
			inBacktick = true
			buf.WriteByte(ch)
		case ';':
			if stmt := strings.TrimSpace(buf.String()); stmt != "" {
				statements = append(statements, stmt)
			}
			buf.Reset()
		default:
			buf.WriteByte(ch)
		}
	}

	if stmt := strings.TrimSpace(buf.String()); stmt != "" {
		statements = append(statements, stmt)
	}
	return statements
}
