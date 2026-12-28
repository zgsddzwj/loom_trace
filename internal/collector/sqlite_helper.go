package collector

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// OpenReadOnlySQLite opens a live SQLite database safely without blocking active IDEs/CLIs.
// It tries a direct read-only connection first; if locked/busy on Windows or WAL-active,
// it snapshots the db + wal + shm files into a temp directory and cleans up on returned cleanup().
func OpenReadOnlySQLite(dbPath string) (db *sql.DB, cleanup func(), err error) {
	noop := func() {}
	if _, statErr := os.Stat(dbPath); statErr != nil {
		return nil, noop, statErr
	}

	// Copy to temp dir if WAL exists (safest across Windows & Linux, zero lock contention with live IDE/OpenClaw/OpenCode)
	walPath := dbPath + "-wal"
	shmPath := dbPath + "-shm"
	hasWAL := false
	if st, e := os.Stat(walPath); e == nil && st.Size() > 0 {
		hasWAL = true
	}

	if !hasWAL {
		dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(1)", filepath.ToSlash(dbPath))
		conn, openErr := sql.Open("sqlite", dsn)
		if openErr == nil {
			if pingErr := conn.Ping(); pingErr == nil {
				return conn, func() { _ = conn.Close() }, nil
			}
			_ = conn.Close()
		}
	}

	// Snapshot copy fallback (safe for active WAL databases)
	tmpDir, err := os.MkdirTemp("", "loom-sqlite-*")
	if err != nil {
		return nil, noop, err
	}
	base := filepath.Base(dbPath)
	dstDB := filepath.Join(tmpDir, base)
	if err := copyFile(dbPath, dstDB); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, noop, err
	}
	_ = copyFile(walPath, dstDB+"-wal")
	_ = copyFile(shmPath, dstDB+"-shm")

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(2000)&_pragma=query_only(1)", filepath.ToSlash(dstDB))
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, noop, err
	}
	return conn, func() {
		_ = conn.Close()
		_ = os.RemoveAll(tmpDir)
	}, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
