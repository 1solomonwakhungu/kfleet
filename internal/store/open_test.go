package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenNamesTheUnusableDatabasePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "kfleet.db")
	st, err := Open(path)
	if err == nil {
		_ = st.Close()
		t.Fatal("Open() error = nil, want an error")
	}
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), path) {
		t.Fatalf("Open() error = %v, want it to name %s and the missing directory", err, path)
	}
}

// The database holds password hashes and the audit log.
func TestNewDatabaseIsPrivateToItsOwner(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "kfleet.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"kfleet.db", "kfleet.db-wal", "kfleet.db-shm"} {
		info, err := os.Stat(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("%s mode = %o, want 600", name, mode)
		}
	}
}
