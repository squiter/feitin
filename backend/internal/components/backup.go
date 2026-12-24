package components

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// BackupFileInfo describes a persisted SQLite snapshot file.
type BackupFileInfo struct {
	Filename  string    `json:"filename"`
	SizeBytes int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
}

// SQLiteBackupManager creates consistent online SQLite snapshots using VACUUM INTO
// and prunes snapshots older than RetentionDays.
type SQLiteBackupManager struct {
	db            *sql.DB
	backupDir     string
	retentionDays int
	mu            sync.Mutex
}

// NewSQLiteBackupManager initializes a backup manager writing to backupDir.
func NewSQLiteBackupManager(db *sql.DB, backupDir string, retentionDays int) *SQLiteBackupManager {
	if retentionDays <= 0 {
		retentionDays = 14
	}
	return &SQLiteBackupManager{
		db:            db,
		backupDir:     backupDir,
		retentionDays: retentionDays,
	}
}

// CreateSnapshot writes a consistent online SQLite copy via VACUUM INTO and prunes old snapshots.
func (m *SQLiteBackupManager) CreateSnapshot(ctx context.Context, now time.Time) (BackupFileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := os.MkdirAll(m.backupDir, 0o750); err != nil {
		return BackupFileInfo{}, fmt.Errorf("mkdir backup dir: %w", err)
	}

	filename := fmt.Sprintf("feitin-%s.db", now.In(time.Local).Format("2006-01-02-150405"))
	destPath := filepath.Join(m.backupDir, filename)
	_ = os.Remove(destPath)

	escaped := strings.ReplaceAll(destPath, "'", "''")
	if _, err := m.db.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		return BackupFileInfo{}, fmt.Errorf("sqlite vacuum into: %w", err)
	}

	st, err := os.Stat(destPath)
	if err != nil {
		return BackupFileInfo{}, fmt.Errorf("stat backup file: %w", err)
	}

	m.pruneOldLocked(now)

	return BackupFileInfo{
		Filename:  filename,
		SizeBytes: st.Size(),
		CreatedAt: st.ModTime().UTC(),
	}, nil
}

// ListSnapshots returns existing feitin-*.db backups newest-first.
func (m *SQLiteBackupManager) ListSnapshots() ([]BackupFileInfo, error) {
	entries, err := os.ReadDir(m.backupDir)
	if os.IsNotExist(err) {
		return []BackupFileInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read backup dir: %w", err)
	}

	var out []BackupFileInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "feitin-") || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupFileInfo{
			Filename:  e.Name(),
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// CreateTempSnapshot creates an online snapshot in a temporary file for direct HTTP download.
// Caller is responsible for removing the returned file path.
func (m *SQLiteBackupManager) CreateTempSnapshot(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	tmpFile, err := os.CreateTemp("", "feitin-download-*.db")
	if err != nil {
		return "", fmt.Errorf("create temp backup file: %w", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(tmpPath)

	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := m.db.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("sqlite vacuum into temp: %w", err)
	}
	return tmpPath, nil
}

// EnsureDailyBackup creates today's automatic snapshot if no snapshot exists for today's local date.
func (m *SQLiteBackupManager) EnsureDailyBackup(ctx context.Context, now time.Time) error {
	todayPrefix := fmt.Sprintf("feitin-%s", now.In(time.Local).Format("2006-01-02"))
	existing, err := m.ListSnapshots()
	if err == nil {
		for _, f := range existing {
			if strings.HasPrefix(f.Filename, todayPrefix) {
				return nil
			}
		}
	}
	_, err = m.CreateSnapshot(ctx, now)
	return err
}

func (m *SQLiteBackupManager) pruneOldLocked(now time.Time) {
	cutoff := now.AddDate(0, 0, -m.retentionDays)
	entries, err := os.ReadDir(m.backupDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "feitin-") || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(m.backupDir, e.Name()))
		}
	}
}
