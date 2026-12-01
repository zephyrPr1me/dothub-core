// Package backup creates timestamped snapshots of live files before any
// restore operation.  A restore must never proceed if its backup fails.
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zephyrPr1me/dothub-core/internal/config"
)

// Snapshot copies src into backupsDir with a timestamped name:
//
//	<backupsDir>/<basename>.<YYYYMMDD-HHMMSS>.bak
//
// It returns the absolute path of the backup file so callers can include it
// in their status output.  The backup content is sha256-verified against the
// source before returning; the function aborts and removes the partial backup
// file if the hashes do not match.
func Snapshot(src, backupsDir string) (backupPath string, err error) {
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		return "", fmt.Errorf("cannot create backups directory: %w", err)
	}

	// Stat the source so we can replicate its permissions.
	srcInfo, err := os.Stat(src)
	if err != nil {
		return "", fmt.Errorf("cannot stat source file for backup: %w", err)
	}
	if !srcInfo.Mode().IsRegular() {
		return "", fmt.Errorf("backup source is not a regular file: %s", src)
	}

	now := time.Now()
	ts := fmt.Sprintf("%s-%09d", now.Format("20060102-150405"), now.Nanosecond())
	basename := filepath.Base(src)
	backupPath = filepath.Join(backupsDir, basename+"."+ts+".bak")

	// Copy preserving permissions.
	if err := copyWithPerms(src, backupPath, srcInfo.Mode()); err != nil {
		return "", fmt.Errorf("cannot write backup file: %w", err)
	}

	// Verify the backup matches the source.
	srcHash, err := config.HashFile(src)
	if err != nil {
		_ = os.Remove(backupPath)
		return "", fmt.Errorf("cannot hash source file: %w", err)
	}
	bakHash, err := config.HashFile(backupPath)
	if err != nil {
		_ = os.Remove(backupPath)
		return "", fmt.Errorf("cannot hash backup file: %w", err)
	}
	if srcHash != bakHash {
		_ = os.Remove(backupPath)
		return "", fmt.Errorf(
			"backup integrity check failed: source sha256=%s backup sha256=%s",
			srcHash, bakHash,
		)
	}

	return backupPath, nil
}

// copyWithPerms copies src → dst with explicit file mode.
// dst is written atomically via a sibling temp file.
func copyWithPerms(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	for {
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				out.Close()
				_ = os.Remove(tmp)
				return writeErr
			}
		}
		if readErr != nil {
			break
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
