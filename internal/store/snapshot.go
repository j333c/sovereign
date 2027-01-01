package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
)

// CreateSnapshot creates an atomic SQLite snapshot at destPath using VACUUM INTO.
// It writes to a temporary file first and atomically renames so any failure preserves
// a pre-existing snapshot at destPath.
func (d *DB) CreateSnapshot(ctx context.Context, destPath string) error {
	if destPath == "" {
		return errors.New("destination snapshot path cannot be empty")
	}

	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("failed to create directory for snapshot %q: %w", dir, err)
	}

	// Checkpoint WAL to flush pending writes
	_ = d.FlushWAL(ctx)

	tmpFile, err := os.CreateTemp(dir, ".snapshot-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp snapshot file: %w", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	// SQLite VACUUM INTO requires the destination file to not exist yet.
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	d.mu.RLock()
	db := d.DB
	d.mu.RUnlock()
	if db == nil {
		return errors.New("database handle is nil")
	}

	// Execute VACUUM INTO with parameter or escaped fallback
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", tmpPath)
	if err != nil {
		escaped := strings.ReplaceAll(tmpPath, "'", "''")
		if _, errFallback := db.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped)); errFallback != nil {
			return fmt.Errorf("vacuum into failed: %w", errFallback)
		}
	}

	if err := os.Chmod(tmpPath, 0600); err != nil {
		return fmt.Errorf("failed to restrict snapshot permissions: %w", err)
	}

	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("failed to finalize snapshot at %q: %w", destPath, err)
	}

	return nil
}

// RestoreSnapshot safely replaces the active SQLite database with the pre-upgrade snapshot
// at snapshotPath under a write lock. It validates the staged copy (0600) with PRAGMA integrity_check
// BEFORE closing the active connection pool or overwriting the live database file, retains a rollback
// copy of the previous database until reopen and WAL/synchronous checks pass, and enforces WAL durability.
func (d *DB) RestoreSnapshot(ctx context.Context, snapshotPath string) error {
	if snapshotPath == "" {
		return errors.New("snapshot path cannot be empty")
	}

	fi, err := os.Stat(snapshotPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("snapshot file does not exist: %s", snapshotPath)
		}
		return fmt.Errorf("failed to stat snapshot file %s: %w", snapshotPath, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("snapshot path is a directory, expected file: %s", snapshotPath)
	}

	// Ensure snapshot does not resolve to the same destination file
	absSnapshot, err1 := filepath.Abs(snapshotPath)
	absDest, err2 := filepath.Abs(d.path)
	if err1 == nil && err2 == nil && absSnapshot == absDest {
		return errors.New("snapshot path cannot be the same as the database file")
	}
	if destFi, err := os.Stat(d.path); err == nil && os.SameFile(fi, destFi) {
		return errors.New("snapshot path cannot be the same as the database file")
	}

	dir := filepath.Dir(d.path)

	// 1. Stage snapshot copy to a private (0600) temp file and verify integrity BEFORE touching live DB.
	tmpFile, err := os.CreateTemp(dir, ".restore-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create staging file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to restrict staging file permissions: %w", err)
	}

	srcFile, err := os.Open(snapshotPath)
	if err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to open snapshot file %s: %w", snapshotPath, err)
	}
	if _, err := io.Copy(tmpFile, srcFile); err != nil {
		_ = srcFile.Close()
		_ = tmpFile.Close()
		return fmt.Errorf("failed to copy snapshot content to staging file: %w", err)
	}
	_ = srcFile.Close()
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to sync staging file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close staging file: %w", err)
	}

	if err := verifySQLiteFileIntegrity(ctx, tmpPath); err != nil {
		return fmt.Errorf("snapshot integrity validation failed: %w", err)
	}

	// 2. Acquire exclusive write lock to flush, close, swap, and reopen atomically.
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.DB != nil {
		_, _ = d.DB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);")
		if err := d.DB.Close(); err != nil {
			return fmt.Errorf("failed to close active database connection pool: %w", err)
		}
		d.DB = nil
	}

	// Remove stale WAL/SHM files before replacing main DB file.
	_ = os.Remove(d.path + "-wal")
	_ = os.Remove(d.path + "-shm")

	// Preserve existing live DB temporarily so we can roll back if reopen fails.
	prevBackupPath := ""
	if _, err := os.Stat(d.path); err == nil {
		bkFile, bkErr := os.CreateTemp(dir, ".restore-prev-*.bak")
		if bkErr == nil {
			prevBackupPath = bkFile.Name()
			_ = bkFile.Close()
			_ = os.Remove(prevBackupPath)
			if err := os.Rename(d.path, prevBackupPath); err != nil {
				prevBackupPath = ""
			}
		}
	}

	rollbackPrev := func() {
		if prevBackupPath != "" {
			_ = os.Remove(d.path + "-wal")
			_ = os.Remove(d.path + "-shm")
			_ = os.Rename(prevBackupPath, d.path)
			if restored, rErr := openVerifiedSQLite(ctx, d.path); rErr == nil {
				d.DB = restored
			}
		}
	}

	if err := os.Rename(tmpPath, d.path); err != nil {
		rollbackPrev()
		return fmt.Errorf("failed to replace database file %s with snapshot: %w", d.path, err)
	}

	newDB, err := openVerifiedSQLite(ctx, d.path)
	if err != nil {
		rollbackPrev()
		return err
	}

	if prevBackupPath != "" {
		_ = os.Remove(prevBackupPath)
	}

	d.DB = newDB
	return nil
}

func openVerifiedSQLite(ctx context.Context, dbPath string) (*sql.DB, error) {
	separator := "?"
	if strings.Contains(dbPath, "?") {
		separator = "&"
	}
	dsn := fmt.Sprintf("%s%s_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", dbPath, separator)

	newDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to reopen sqlite database: %w", err)
	}

	newDB.SetMaxOpenConns(1)
	newDB.SetMaxIdleConns(1)
	newDB.SetConnMaxLifetime(0)

	var journalMode string
	if err := newDB.QueryRowContext(ctx, "PRAGMA journal_mode = WAL;").Scan(&journalMode); err != nil {
		newDB.Close()
		return nil, fmt.Errorf("failed to enforce journal_mode=WAL on reopened database: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(journalMode)) != "wal" {
		newDB.Close()
		return nil, fmt.Errorf("expected journal_mode WAL on reopened database, got: %s", journalMode)
	}

	if _, err := newDB.ExecContext(ctx, "PRAGMA synchronous = NORMAL;"); err != nil {
		newDB.Close()
		return nil, fmt.Errorf("failed to apply synchronous=NORMAL on reopened database: %w", err)
	}

	var syncMode int
	if err := newDB.QueryRowContext(ctx, "PRAGMA synchronous;").Scan(&syncMode); err != nil {
		newDB.Close()
		return nil, fmt.Errorf("failed to verify pragma synchronous on reopened database: %w", err)
	}
	if syncMode != 1 {
		newDB.Close()
		return nil, fmt.Errorf("expected synchronous=1 (NORMAL) on reopened database, got: %d", syncMode)
	}

	var result string
	if err := newDB.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&result); err != nil {
		newDB.Close()
		return nil, fmt.Errorf("integrity check failed after restore: %w", err)
	}
	if result != "ok" {
		newDB.Close()
		return nil, fmt.Errorf("database corrupted after restore: %s", result)
	}

	return newDB, nil
}

func verifySQLiteFileIntegrity(ctx context.Context, path string) error {
	// Open read-only without mutating journal mode before live swap.
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	dsn := fmt.Sprintf("file:%s%smode=ro&_pragma=busy_timeout(5000)", path, separator)
	checkDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("failed to open staged snapshot: %w", err)
	}
	defer checkDB.Close()

	checkDB.SetMaxOpenConns(1)
	var result string
	if err := checkDB.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&result); err != nil {
		return fmt.Errorf("integrity check error: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("database corrupted: %s", result)
	}
	return nil
}
