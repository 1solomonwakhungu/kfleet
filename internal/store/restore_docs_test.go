package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

// Runs the restore commands from docs/authentication.md against a database the
// hub did not close, which is when an operator is most likely to need them.
func TestDocumentedRestoreAfterCrash(t *testing.T) {
	ctx := context.Background()
	live, data := t.TempDir(), t.TempDir()

	st, err := Open(filepath.Join(live, "kfleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	createClusters(t, st, "before-backup", 1)

	db, err := sql.Open("sqlite", filepath.Join(live, "kfleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("VACUUM INTO ?", filepath.Join(data, "kfleet-backup.db")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	createClusters(t, st, "after-backup", 3)

	// Copying the files of an open database leaves what a crash leaves.
	for _, name := range []string{"kfleet.db", "kfleet.db-wal", "kfleet.db-shm"} {
		contents, err := os.ReadFile(filepath.Join(live, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	restore := exec.Command("sh", "-ec", documentedRestoreCommands(t))
	restore.Dir = data
	if output, err := restore.CombinedOutput(); err != nil {
		t.Fatalf("documented restore failed: %v\n%s", err, output)
	}

	restored, err := Open(filepath.Join(data, "kfleet.db"))
	if err != nil {
		t.Fatalf("open restored database: %v", err)
	}
	t.Cleanup(func() { _ = restored.Close() })
	clusters, err := restored.ListClusters(ctx)
	if err != nil {
		t.Fatalf("list clusters after restore: %v", err)
	}
	if len(clusters) != 1 {
		t.Fatalf("restored database has %d clusters, want only the 1 from the backup", len(clusters))
	}
}

func createClusters(t *testing.T, st Store, prefix string, count int) {
	t.Helper()
	for i := range count {
		name := fmt.Sprintf("%s-%d", prefix, i)
		if err := st.CreateCluster(context.Background(), types.Cluster{ID: name, Name: name, RegisteredAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
}

// documentedRestoreCommands returns the first shell block after the
// "#### Restore" heading.
func documentedRestoreCommands(t *testing.T) string {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "authentication.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(doc), "\n#### Restore\n")
	if !found {
		t.Fatal("docs/authentication.md has no Restore section with commands")
	}
	_, block, found := strings.Cut(section, "```bash\n")
	if !found {
		t.Fatal("the Restore section has no shell block")
	}
	commands, _, _ := strings.Cut(block, "```")
	return commands
}
