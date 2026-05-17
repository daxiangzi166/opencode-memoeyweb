package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Result struct {
	ProjectOK  bool   `json:"project_ok"`
	GlobalOK   bool   `json:"global_ok"`
	ProjectErr string `json:"project_error,omitempty"`
	GlobalErr  string `json:"global_error,omitempty"`
	Duration   string `json:"duration"`
}

var mu sync.Mutex

func BackupDB(srcPath, dstPath string) error {
	if _, err := os.Stat(srcPath); os.IsNotExist(err) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}

	if err := os.Remove(dstPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove old backup: %w", err)
	}

	srcDB, err := sql.Open("sqlite3", srcPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer srcDB.Close()

	_, err = srcDB.Exec("VACUUM INTO ?", dstPath)
	if err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}

	verifyDB, err := sql.Open("sqlite3", dstPath+"?_journal_mode=WAL")
	if err != nil {
		return fmt.Errorf("verify open: %w", err)
	}
	defer verifyDB.Close()
	if err := verifyDB.Ping(); err != nil {
		return fmt.Errorf("verify backup: %w", err)
	}

	return nil
}

func ShouldBackup(backupPath string, interval time.Duration) bool {
	info, err := os.Stat(backupPath)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		return true
	}

	age := time.Since(info.ModTime())
	if age < 0 {
		return true
	}

	return age >= interval
}

func DoBackup(projectPath, globalPath, backupDir string, interval time.Duration) (*Result, error) {
	mu.Lock()
	defer mu.Unlock()

	start := time.Now()
	result := &Result{}

	projectBackup := filepath.Join(backupDir, "project.db.bak")
	globalBackup := filepath.Join(backupDir, "global.db.bak")

	if ShouldBackup(projectBackup, interval) {
		if err := BackupDB(projectPath, projectBackup); err != nil {
			result.ProjectErr = err.Error()
		} else {
			result.ProjectOK = true
		}
	}

	if ShouldBackup(globalBackup, interval) {
		if err := BackupDB(globalPath, globalBackup); err != nil {
			result.GlobalErr = err.Error()
		} else {
			result.GlobalOK = true
		}
	}

	result.Duration = time.Since(start).String()
	return result, nil
}
