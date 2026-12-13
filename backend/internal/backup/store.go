package backup

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store persists backup metadata in user.db.
type Store struct {
	db *sql.DB
}

// OpenStore opens (or creates) the user.db at path and applies schema migrations.
func OpenStore(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(30000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open user.db: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping user.db: %w", err)
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate user.db: %w", err)
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS backups (
			id             TEXT    NOT NULL PRIMARY KEY,
			name           TEXT    NOT NULL,
			notes          TEXT    NOT NULL DEFAULT '',
			created_at     INTEGER NOT NULL,
			size_bytes     INTEGER NOT NULL DEFAULT 0,
			file_count     INTEGER NOT NULL DEFAULT 0,
			locked         INTEGER NOT NULL DEFAULT 0,
			trigger_reason TEXT    NOT NULL DEFAULT 'manual'
		)
	`); err != nil {
		return err
	}
	// Idempotent column additions for existing databases. The
	// "duplicate column name" error is the expected path on every run
	// after the first; any other error should surface.
	for _, col := range []string{
		`ALTER TABLE backups ADD COLUMN locked         INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE backups ADD COLUMN trigger_reason TEXT    NOT NULL DEFAULT 'manual'`,
		`ALTER TABLE backups ADD COLUMN content_hash   TEXT    NOT NULL DEFAULT ''`,
	} {
		if _, err := s.db.Exec(col); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("add column: %w", err)
		}
	}
	return s.migrateHistory()
}

// Insert persists a new backup record.
func (s *Store) Insert(b *Backup) error {
	_, err := s.db.Exec(
		`INSERT INTO backups (id, name, notes, created_at, size_bytes, file_count, locked, trigger_reason, content_hash)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.Name, b.Notes, b.CreatedAt.Unix(), b.SizeBytes, b.FileCount, b.Locked, b.TriggerReason, b.ContentHash,
	)
	if err != nil {
		return fmt.Errorf("insert backup: %w", err)
	}
	return nil
}

// List returns all backups ordered newest-first.
func (s *Store) List() ([]*Backup, error) {
	rows, err := s.db.Query(
		`SELECT id, name, notes, created_at, size_bytes, file_count, locked, trigger_reason
		 FROM backups ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	defer rows.Close()

	var backups []*Backup
	for rows.Next() {
		b, err := scanBackup(rows)
		if err != nil {
			return nil, err
		}
		backups = append(backups, b)
	}
	return backups, rows.Err()
}

// Get returns the backup with the given ID, or sql.ErrNoRows if not found.
func (s *Store) Get(id string) (*Backup, error) {
	row := s.db.QueryRow(
		`SELECT id, name, notes, created_at, size_bytes, file_count, locked, trigger_reason
		 FROM backups WHERE id = ?`, id,
	)
	b, err := scanBackup(row)
	if err != nil {
		return nil, fmt.Errorf("get backup %s: %w", id, err)
	}
	return b, nil
}

// LatestHash returns the content hash of the newest backup ("" when there
// are none, or it predates hashing).
func (s *Store) LatestHash() (string, error) {
	var h string
	err := s.db.QueryRow(`SELECT content_hash FROM backups ORDER BY created_at DESC LIMIT 1`).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return h, err
}

// Count returns the total number of backups.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM backups`).Scan(&n)
	return n, err
}

// OldestUnlocked returns up to n of the oldest unlocked backup IDs (oldest first).
func (s *Store) OldestUnlocked(n int) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id FROM backups WHERE locked = 0 ORDER BY created_at ASC LIMIT ?`, n,
	)
	if err != nil {
		return nil, fmt.Errorf("oldest unlocked: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetLocked updates the locked flag for a backup.
func (s *Store) SetLocked(id string, locked bool) error {
	_, err := s.db.Exec(`UPDATE backups SET locked = ? WHERE id = ?`, locked, id)
	if err != nil {
		return fmt.Errorf("set locked %s: %w", id, err)
	}
	return nil
}

// Delete removes the backup record with the given ID.
func (s *Store) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM backups WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete backup %s: %w", id, err)
	}
	return nil
}

type scanner interface {
	Scan(...any) error
}

func scanBackup(row scanner) (*Backup, error) {
	var b Backup
	var unixSec int64
	var locked int
	if err := row.Scan(&b.ID, &b.Name, &b.Notes, &unixSec, &b.SizeBytes, &b.FileCount, &locked, &b.TriggerReason); err != nil {
		return nil, err
	}
	b.CreatedAt = time.Unix(unixSec, 0).UTC()
	b.Locked = locked != 0
	return &b, nil
}
