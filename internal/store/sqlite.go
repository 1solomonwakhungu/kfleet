package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/1solomonwakhungu/kfleet/pkg/types"
	_ "modernc.org/sqlite" // pure-Go SQLite driver; registers with database/sql for CGO-free builds
)

const createClustersTable = `
CREATE TABLE IF NOT EXISTS clusters (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL DEFAULT 'default',
	name TEXT NOT NULL,
	health TEXT NOT NULL,
	version TEXT,
	agent_version TEXT NOT NULL DEFAULT '',
	node_count INTEGER,
	pod_count INTEGER,
	registered_at TIMESTAMP,
	last_heartbeat TIMESTAMP,
	labels TEXT,
	UNIQUE (tenant_id, name)
)`

const createAgentsTable = `
CREATE TABLE IF NOT EXISTS agents (
	cluster_id TEXT PRIMARY KEY,
	token_hash TEXT NOT NULL,
	approved INTEGER NOT NULL DEFAULT 0 CHECK (approved IN (0, 1)),
	issued_at TIMESTAMP NOT NULL,
	last_heartbeat TIMESTAMP,
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotNodesTable = `
CREATE TABLE IF NOT EXISTS snapshot_nodes (
	cluster_id TEXT NOT NULL,
	name TEXT NOT NULL,
	status TEXT NOT NULL,
	roles TEXT NOT NULL,
	version TEXT NOT NULL,
	cpu_capacity TEXT NOT NULL,
	memory_capacity TEXT NOT NULL,
	ready INTEGER NOT NULL CHECK (ready IN (0, 1)),
	PRIMARY KEY (cluster_id, name),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotPodsTable = `
CREATE TABLE IF NOT EXISTS snapshot_pods (
	cluster_id TEXT NOT NULL,
	namespace TEXT NOT NULL,
	name TEXT NOT NULL,
	phase TEXT NOT NULL,
	node_name TEXT NOT NULL,
	restart_count INTEGER NOT NULL,
	ready INTEGER NOT NULL CHECK (ready IN (0, 1)),
	start_time TIMESTAMP NOT NULL,
	security_context_known INTEGER NOT NULL DEFAULT 0 CHECK (security_context_known IN (0, 1)),
	privileged INTEGER NOT NULL DEFAULT 0 CHECK (privileged IN (0, 1)),
	run_as_non_root INTEGER NOT NULL DEFAULT 0 CHECK (run_as_non_root IN (0, 1)),
	read_only_root_filesystem INTEGER NOT NULL DEFAULT 0 CHECK (read_only_root_filesystem IN (0, 1)),
	allows_privilege_escalation INTEGER NOT NULL DEFAULT 0 CHECK (allows_privilege_escalation IN (0, 1)),
	capabilities_dropped_all INTEGER NOT NULL DEFAULT 0 CHECK (capabilities_dropped_all IN (0, 1)),
	host_network INTEGER NOT NULL DEFAULT 0 CHECK (host_network IN (0, 1)),
	host_pid INTEGER NOT NULL DEFAULT 0 CHECK (host_pid IN (0, 1)),
	host_ipc INTEGER NOT NULL DEFAULT 0 CHECK (host_ipc IN (0, 1)),
	PRIMARY KEY (cluster_id, namespace, name),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotServicesTable = `
CREATE TABLE IF NOT EXISTS snapshot_services (
	cluster_id TEXT NOT NULL,
	namespace TEXT NOT NULL,
	name TEXT NOT NULL,
	type TEXT NOT NULL,
	cluster_ip TEXT NOT NULL,
	external_ips TEXT NOT NULL,
	ports TEXT NOT NULL,
	age TEXT NOT NULL,
	PRIMARY KEY (cluster_id, namespace, name),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotDeploymentsTable = `
CREATE TABLE IF NOT EXISTS snapshot_deployments (
	cluster_id TEXT NOT NULL,
	namespace TEXT NOT NULL,
	name TEXT NOT NULL,
	ready_replicas INTEGER NOT NULL,
	desired_replicas INTEGER NOT NULL,
	updated_replicas INTEGER NOT NULL,
	available_replicas INTEGER NOT NULL,
	age TEXT NOT NULL,
	config_hash TEXT NOT NULL DEFAULT '',
	images TEXT NOT NULL DEFAULT '[]',
	PRIMARY KEY (cluster_id, namespace, name),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotNamespacesTable = `
CREATE TABLE IF NOT EXISTS snapshot_namespaces (
	cluster_id TEXT NOT NULL,
	name TEXT NOT NULL,
	labels TEXT NOT NULL,
	PRIMARY KEY (cluster_id, name),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

const createSnapshotEventsTable = `
CREATE TABLE IF NOT EXISTS snapshot_events (
	cluster_id TEXT NOT NULL,
	sequence INTEGER NOT NULL,
	namespace TEXT NOT NULL,
	reason TEXT NOT NULL,
	message TEXT NOT NULL,
	type TEXT NOT NULL,
	count INTEGER NOT NULL,
	last_timestamp TIMESTAMP NOT NULL,
	PRIMARY KEY (cluster_id, sequence),
	FOREIGN KEY (cluster_id) REFERENCES clusters(id) ON DELETE CASCADE
)`

// operational_events is append-only timeline history distinct from the
// replace-on-heartbeat Kubernetes snapshot events. It deliberately has no
// foreign key to clusters so retained history survives cluster deletion.
const createOperationalEventsTable = `
CREATE TABLE IF NOT EXISTS operational_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	tenant_id TEXT NOT NULL DEFAULT 'default',
	cluster_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	message TEXT NOT NULL,
	details TEXT NOT NULL DEFAULT '{}',
	occurred_at TIMESTAMP NOT NULL,
	dedupe_key TEXT,
	UNIQUE (cluster_id, kind, dedupe_key)
)`

const createOperationalEventsClusterIndex = `
CREATE INDEX IF NOT EXISTS idx_operational_events_cluster_time
	ON operational_events (tenant_id, cluster_id, occurred_at, id)`

const createOperationalEventsOccurredIndex = `
CREATE INDEX IF NOT EXISTS idx_operational_events_time
	ON operational_events (tenant_id, occurred_at, id)`

// idx_operational_events_occurred_at serves the retention pruner, which
// filters on occurred_at alone; the tenant-led composite indexes cannot.
const createOperationalEventsOccurredAtIndex = `
CREATE INDEX IF NOT EXISTS idx_operational_events_occurred_at
	ON operational_events (occurred_at)`

const (
	defaultEventPageLimit = 50
	maxEventPageLimit     = 500
)

const createUsersTable = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	username TEXT UNIQUE NOT NULL,
	email TEXT UNIQUE NOT NULL,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'read_only')),
	disabled INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL
)`

const createSessionsTable = `
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	created_at TIMESTAMP NOT NULL,
	expires_at TIMESTAMP NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
)`

const createSessionsUserIndex = `
CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions(user_id)`

const createSessionsExpiryIndex = `
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions(expires_at)`

// createAuditEventsTable stores an append-only security audit log. Rows are
// only ever inserted; see the audit_events_no_update/no_delete triggers
// below, which make mutation attempts fail at the database layer as a
// defense-in-depth backstop to the store never issuing UPDATE/DELETE
// statements against this table.
const createAuditEventsTable = `
CREATE TABLE IF NOT EXISTS audit_events (
	id TEXT PRIMARY KEY,
	occurred_at TIMESTAMP NOT NULL,
	actor_user_id TEXT NOT NULL DEFAULT '',
	actor_username TEXT NOT NULL,
	actor_role TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	target_type TEXT NOT NULL,
	target_id TEXT NOT NULL DEFAULT '',
	outcome TEXT NOT NULL,
	details TEXT NOT NULL DEFAULT '',
	source_ip TEXT NOT NULL DEFAULT ''
)`

const createAuditEventsNoUpdateTrigger = `
CREATE TRIGGER IF NOT EXISTS audit_events_no_update
BEFORE UPDATE ON audit_events
BEGIN
	SELECT RAISE(ABORT, 'audit_events is append-only');
END`

const createAuditEventsNoDeleteTrigger = `
CREATE TRIGGER IF NOT EXISTS audit_events_no_delete
BEFORE DELETE ON audit_events
BEGIN
	SELECT RAISE(ABORT, 'audit_events is append-only');
END`

const createAuditEventsOccurredAtIndex = `
CREATE INDEX IF NOT EXISTS audit_events_occurred_at_idx
ON audit_events(occurred_at DESC, id DESC)`

const createSettingsTable = `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
)`

type sqliteStore struct {
	db *sql.DB
}

// Open opens a SQLite database at dbPath and applies its schema migrations.
func Open(dbPath string) (Store, error) {
	if err := prepareDatabaseFile(dbPath); err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	// Keep PRAGMA foreign_keys effective for every operation by using one
	// connection. SQLite serializes writers regardless, so this also avoids
	// surprising per-connection pragma behavior.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to sqlite database: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable sqlite foreign keys: %w", err)
	}
	// WAL keeps readers unblocked while the single writer commits,
	// synchronous=NORMAL drops the rollback-journal fsync per commit, and
	// busy_timeout lets a contended statement wait instead of failing.
	// journal_mode is persistent but is set on every open for safety; it is
	// skipped for in-memory databases, which cannot use WAL.
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set sqlite busy timeout: %w", err)
	}
	if !isInMemoryPath(dbPath) {
		var journalMode string
		if err := db.QueryRow("PRAGMA journal_mode = WAL").Scan(&journalMode); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("enable sqlite WAL journal mode: %w", err)
		}
		if journalMode != "wal" {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite journal mode = %q, want wal", journalMode)
		}
	}
	if _, err := db.Exec("PRAGMA synchronous = NORMAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set sqlite synchronous mode: %w", err)
	}
	for _, migration := range []struct {
		name string
		sql  string
	}{
		{name: "clusters", sql: createClustersTable},
		{name: "agents", sql: createAgentsTable},
		{name: "snapshot nodes", sql: createSnapshotNodesTable},
		{name: "snapshot pods", sql: createSnapshotPodsTable},
		{name: "snapshot services", sql: createSnapshotServicesTable},
		{name: "snapshot deployments", sql: createSnapshotDeploymentsTable},
		{name: "snapshot namespaces", sql: createSnapshotNamespacesTable},
		{name: "snapshot events", sql: createSnapshotEventsTable},
		{name: "alert rules", sql: createAlertRulesTable},
		{name: "alerts", sql: createAlertsTable},
		{name: "alert history index", sql: createAlertHistoryIndex},
		{name: "alert delivery index", sql: createAlertDeliveryIndex},
		{name: "operational events", sql: createOperationalEventsTable},
		{name: "operational events cluster index", sql: createOperationalEventsClusterIndex},
		{name: "operational events occurred index", sql: createOperationalEventsOccurredIndex},
		{name: "operational events occurred-at index", sql: createOperationalEventsOccurredAtIndex},
		{name: "users", sql: createUsersTable},
		{name: "sessions", sql: createSessionsTable},
		{name: "sessions user index", sql: createSessionsUserIndex},
		{name: "sessions expiry index", sql: createSessionsExpiryIndex},
		{name: "audit events", sql: createAuditEventsTable},
		{name: "audit events no-update trigger", sql: createAuditEventsNoUpdateTrigger},
		{name: "audit events no-delete trigger", sql: createAuditEventsNoDeleteTrigger},
		{name: "audit events occurred-at index", sql: createAuditEventsOccurredAtIndex},
		{name: "settings", sql: createSettingsTable},
	} {
		if _, err := db.Exec(migration.sql); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("migrate %s table: %w", migration.name, err)
		}
	}
	if err := ensureColumn(db, "clusters", "agent_version", "TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate clusters agent_version column: %w", err)
	}
	for _, column := range []struct {
		table, name, definition string
	}{
		{table: "clusters", name: "tenant_id", definition: "TEXT NOT NULL DEFAULT 'default'"},
		{table: "alerts", name: "tenant_id", definition: "TEXT NOT NULL DEFAULT 'default'"},
		{table: "snapshot_pods", name: "security_context_known", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "privileged", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "run_as_non_root", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "read_only_root_filesystem", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "allows_privilege_escalation", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "capabilities_dropped_all", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "host_network", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "host_pid", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_pods", name: "host_ipc", definition: "INTEGER NOT NULL DEFAULT 0"},
		{table: "snapshot_deployments", name: "config_hash", definition: "TEXT NOT NULL DEFAULT ''"},
		{table: "snapshot_deployments", name: "images", definition: "TEXT NOT NULL DEFAULT '[]'"},
		{table: "snapshot_events", name: "involved_object", definition: "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, column.table, column.name, column.definition); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("migrate %s %s column: %w", column.table, column.name, err)
		}
	}
	if _, err := db.Exec(createAlertTenantHistoryIndex); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate alert tenant history index: %w", err)
	}
	if err := seedDefaultAlertRules(db, time.Now().UTC()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("seed default alert rules: %w", err)
	}

	return &sqliteStore{db: db}, nil
}

// isInMemoryPath reports whether the database lives in memory, where WAL
// journaling is unsupported.
func isInMemoryPath(dbPath string) bool {
	return dbPath == ":memory:" || strings.HasPrefix(dbPath, "file::memory:") || strings.Contains(dbPath, "mode=memory")
}

// prepareDatabaseFile creates a missing database file that only its owner can
// read, because it stores password hashes. SQLite gives the -wal and -shm files
// the same mode. It also turns an unusable path into an error that names the
// path and the reason, which SQLite reports as "out of memory".
func prepareDatabaseFile(dbPath string) error {
	if isInMemoryPath(dbPath) || strings.HasPrefix(dbPath, "file:") {
		return nil
	}
	path, _, _ := strings.Cut(dbPath, "?")
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return file.Close()
}

func (s *sqliteStore) CreateCluster(ctx context.Context, cluster types.Cluster) error {
	labels, err := json.Marshal(cluster.Labels)
	if err != nil {
		return fmt.Errorf("encode cluster labels: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO clusters (
			id, tenant_id, name, health, version, agent_version, node_count, pod_count,
			registered_at, last_heartbeat, labels
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cluster.ID,
		normalizeTenantID(cluster.TenantID),
		cluster.Name,
		cluster.Health,
		cluster.Version,
		cluster.AgentVersion,
		cluster.NodeCount,
		cluster.PodCount,
		cluster.RegisteredAt,
		cluster.LastHeartbeat,
		string(labels),
	)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create cluster: %w", err)
	}
	return nil
}

func (s *sqliteStore) GetCluster(ctx context.Context, id string) (types.Cluster, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, name, health, version, agent_version, node_count, pod_count,
		       registered_at, last_heartbeat, labels
		FROM clusters
		WHERE id = ?`, id)

	cluster, err := scanCluster(row)
	if errors.Is(err, sql.ErrNoRows) {
		return types.Cluster{}, ErrNotFound
	}
	if err != nil {
		return types.Cluster{}, fmt.Errorf("get cluster: %w", err)
	}
	return cluster, nil
}

func (s *sqliteStore) GetClusterForTenant(ctx context.Context, tenantID, id string) (types.Cluster, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, name, health, version, agent_version, node_count, pod_count,
		       registered_at, last_heartbeat, labels
		FROM clusters
		WHERE id = ? AND tenant_id = ?`, id, normalizeTenantID(tenantID))
	cluster, err := scanCluster(row)
	if errors.Is(err, sql.ErrNoRows) {
		return types.Cluster{}, ErrNotFound
	}
	if err != nil {
		return types.Cluster{}, fmt.Errorf("get cluster for tenant: %w", err)
	}
	return cluster, nil
}

// CountClusters returns the number of registered clusters. Every cluster has
// exactly one agent, so this is the registered agent count.
func (s *sqliteStore) CountClusters(ctx context.Context) (int64, error) {
	var count int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM clusters`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count clusters: %w", err)
	}
	return count, nil
}

func (s *sqliteStore) ListClusters(ctx context.Context) ([]types.Cluster, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, name, health, version, agent_version, node_count, pod_count,
		       registered_at, last_heartbeat, labels
		FROM clusters
		ORDER BY registered_at, name`)
	if err != nil {
		return nil, fmt.Errorf("list clusters: %w", err)
	}
	defer func() { _ = rows.Close() }()

	clusters := make([]types.Cluster, 0)
	for rows.Next() {
		cluster, err := scanCluster(rows)
		if err != nil {
			return nil, fmt.Errorf("scan cluster: %w", err)
		}
		clusters = append(clusters, cluster)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list clusters: %w", err)
	}
	return clusters, nil
}

func (s *sqliteStore) ListClustersForTenant(ctx context.Context, tenantID string) ([]types.Cluster, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, name, health, version, agent_version, node_count, pod_count,
		       registered_at, last_heartbeat, labels
		FROM clusters
		WHERE tenant_id = ?
		ORDER BY registered_at, name`, normalizeTenantID(tenantID))
	if err != nil {
		return nil, fmt.Errorf("list clusters for tenant: %w", err)
	}
	defer rows.Close()

	clusters := make([]types.Cluster, 0)
	for rows.Next() {
		cluster, err := scanCluster(rows)
		if err != nil {
			return nil, fmt.Errorf("scan tenant cluster: %w", err)
		}
		clusters = append(clusters, cluster)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tenant clusters: %w", err)
	}
	return clusters, nil
}

func (s *sqliteStore) DeleteCluster(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin cluster deletion: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, "DELETE FROM clusters WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete cluster: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return err
	}
	// Alerts outlive the cluster, but no later health change can resolve them.
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `
		UPDATE alerts SET status = ?, resolved_at = ?, updated_at = ?
		WHERE cluster_id = ? AND status IN (?, ?)`,
		types.AlertStatusResolved, now, now, id, types.AlertStatusFiring, types.AlertStatusAcknowledged,
	); err != nil {
		return fmt.Errorf("resolve alerts of deleted cluster: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cluster deletion: %w", err)
	}
	return nil
}

func (s *sqliteStore) UpdateHealth(
	ctx context.Context,
	id string,
	health types.ClusterHealth,
	lastHeartbeat time.Time,
) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE clusters
		SET health = ?, last_heartbeat = ?
		WHERE id = ?`, health, lastHeartbeat, id)
	if err != nil {
		return fmt.Errorf("update cluster health: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE agents SET last_heartbeat = ? WHERE cluster_id = ?`, lastHeartbeat, id); err != nil {
		return fmt.Errorf("update agent heartbeat: %w", err)
	}
	return nil
}

func (s *sqliteStore) IssueAgentToken(ctx context.Context, clusterID, tokenHash string) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO agents (cluster_id, token_hash, approved, issued_at, last_heartbeat)
		SELECT id, ?, 0, ?, NULL FROM clusters WHERE id = ?
		ON CONFLICT(cluster_id) DO UPDATE SET
			token_hash = excluded.token_hash,
			issued_at = excluded.issued_at,
			last_heartbeat = NULL`, tokenHash, time.Now().UTC(), clusterID)
	if err != nil {
		return fmt.Errorf("issue agent token: %w", err)
	}
	return requireAffectedRow(result)
}

func (s *sqliteStore) ValidateAgentToken(ctx context.Context, clusterID, tokenHash string) (bool, error) {
	var approved int
	err := s.db.QueryRowContext(ctx, `
		SELECT approved FROM agents WHERE cluster_id = ? AND token_hash = ?`, clusterID, tokenHash).Scan(&approved)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("validate agent token: %w", err)
	}
	return approved == 1, nil
}

func (s *sqliteStore) ApproveAgent(ctx context.Context, clusterID string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE agents SET approved = 1 WHERE cluster_id = ?`, clusterID)
	if err != nil {
		return fmt.Errorf("approve agent: %w", err)
	}
	return requireAffectedRow(result)
}

func (s *sqliteStore) ListPendingAgents(ctx context.Context) ([]types.Cluster, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.tenant_id, c.name, c.health, c.version, c.agent_version, c.node_count, c.pod_count,
		       c.registered_at, c.last_heartbeat, c.labels
		FROM clusters c
		JOIN agents a ON a.cluster_id = c.id
		WHERE a.approved = 0
		ORDER BY a.issued_at, c.name`)
	if err != nil {
		return nil, fmt.Errorf("list pending agents: %w", err)
	}
	defer func() { _ = rows.Close() }()

	clusters := make([]types.Cluster, 0)
	for rows.Next() {
		cluster, err := scanCluster(rows)
		if err != nil {
			return nil, fmt.Errorf("scan pending agent: %w", err)
		}
		clusters = append(clusters, cluster)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending agents: %w", err)
	}
	return clusters, nil
}

func (s *sqliteStore) ListPendingAgentsForTenant(ctx context.Context, tenantID string) ([]types.Cluster, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.tenant_id, c.name, c.health, c.version, c.agent_version, c.node_count, c.pod_count,
		       c.registered_at, c.last_heartbeat, c.labels
		FROM clusters c
		JOIN agents a ON a.cluster_id = c.id
		WHERE a.approved = 0 AND c.tenant_id = ?
		ORDER BY a.issued_at, c.name`, normalizeTenantID(tenantID))
	if err != nil {
		return nil, fmt.Errorf("list pending agents for tenant: %w", err)
	}
	defer rows.Close()

	clusters := make([]types.Cluster, 0)
	for rows.Next() {
		cluster, err := scanCluster(rows)
		if err != nil {
			return nil, fmt.Errorf("scan tenant pending agent: %w", err)
		}
		clusters = append(clusters, cluster)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tenant pending agents: %w", err)
	}
	return clusters, nil
}

func (s *sqliteStore) UpdateSnapshot(
	ctx context.Context,
	id string,
	nodeCount, podCount int,
	version string,
) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE clusters
		SET node_count = ?, pod_count = ?, version = ?
		WHERE id = ?`, nodeCount, podCount, version, id)
	if err != nil {
		return fmt.Errorf("update cluster snapshot: %w", err)
	}
	return requireAffectedRow(result)
}

func (s *sqliteStore) ReplaceSnapshot(
	ctx context.Context,
	id string,
	snapshot types.ClusterSnapshot,
	version, agentVersion string,
	health types.ClusterHealth,
	lastHeartbeat time.Time,
) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin snapshot transaction: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	result, err := tx.ExecContext(ctx, `
		UPDATE clusters
		SET node_count = ?, pod_count = ?, version = ?, agent_version = ?, health = ?, last_heartbeat = ?
		WHERE id = ?`, len(snapshot.Nodes), len(snapshot.Pods), version, agentVersion, health, lastHeartbeat, id)
	if err != nil {
		return fmt.Errorf("update snapshot metadata: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agents SET last_heartbeat = ? WHERE cluster_id = ?`, lastHeartbeat, id); err != nil {
		return fmt.Errorf("update snapshot heartbeat: %w", err)
	}

	for _, table := range []string{
		"snapshot_nodes",
		"snapshot_pods",
		"snapshot_services",
		"snapshot_deployments",
		"snapshot_namespaces",
		"snapshot_events",
	} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE cluster_id = ?", id); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}

	for _, node := range snapshot.Nodes {
		roles, marshalErr := json.Marshal(nonNil(node.Roles))
		if marshalErr != nil {
			return fmt.Errorf("encode node roles: %w", marshalErr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_nodes (
				cluster_id, name, status, roles, version, cpu_capacity, memory_capacity, ready
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, node.Name, node.Status, string(roles), node.Version,
			node.CPUCapacity, node.MemoryCapacity, boolInt(node.Ready)); err != nil {
			return fmt.Errorf("insert snapshot node: %w", err)
		}
	}
	for _, pod := range snapshot.Pods {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_pods (
				cluster_id, namespace, name, phase, node_name, restart_count, ready, start_time,
				security_context_known, privileged, run_as_non_root, read_only_root_filesystem,
				allows_privilege_escalation, capabilities_dropped_all, host_network, host_pid, host_ipc
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, pod.Namespace, pod.Name, pod.Phase, pod.NodeName,
			pod.RestartCount, boolInt(pod.Ready), pod.StartTime,
			boolInt(pod.SecurityContextKnown), boolInt(pod.Privileged),
			boolInt(pod.RunAsNonRoot), boolInt(pod.ReadOnlyRootFilesystem),
			boolInt(pod.AllowsPrivilegeEscalation), boolInt(pod.CapabilitiesDroppedAll),
			boolInt(pod.HostNetwork), boolInt(pod.HostPID), boolInt(pod.HostIPC)); err != nil {
			return fmt.Errorf("insert snapshot pod: %w", err)
		}
	}
	for _, service := range snapshot.Services {
		externalIPs, marshalErr := json.Marshal(nonNil(service.ExternalIPs))
		if marshalErr != nil {
			return fmt.Errorf("encode service external IPs: %w", marshalErr)
		}
		ports, marshalErr := json.Marshal(nonNil(service.Ports))
		if marshalErr != nil {
			return fmt.Errorf("encode service ports: %w", marshalErr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_services (
				cluster_id, namespace, name, type, cluster_ip, external_ips, ports, age
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, service.Namespace, service.Name, service.Type, service.ClusterIP,
			string(externalIPs), string(ports), service.Age); err != nil {
			return fmt.Errorf("insert snapshot service: %w", err)
		}
	}
	for _, deployment := range snapshot.Deployments {
		images, marshalErr := json.Marshal(nonNil(deployment.Images))
		if marshalErr != nil {
			return fmt.Errorf("encode deployment images: %w", marshalErr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_deployments (
				cluster_id, namespace, name, ready_replicas, desired_replicas,
				updated_replicas, available_replicas, age, config_hash, images
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, deployment.Namespace, deployment.Name, deployment.ReadyReplicas,
			deployment.DesiredReplicas, deployment.UpdatedReplicas,
			deployment.AvailableReplicas, deployment.Age, deployment.ConfigHash, string(images)); err != nil {
			return fmt.Errorf("insert snapshot deployment: %w", err)
		}
	}
	for _, namespace := range snapshot.Namespaces {
		labels, marshalErr := json.Marshal(namespace.Labels)
		if marshalErr != nil {
			return fmt.Errorf("encode namespace labels: %w", marshalErr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_namespaces (cluster_id, name, labels)
			VALUES (?, ?, ?)`, id, namespace.Name, string(labels)); err != nil {
			return fmt.Errorf("insert snapshot namespace: %w", err)
		}
	}
	for index, event := range snapshot.Events {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_events (
				cluster_id, sequence, namespace, reason, message, type, involved_object, count, last_timestamp
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, index, event.Namespace, event.Reason, event.Message,
			event.Type, event.InvolvedObject, event.Count, event.LastTimestamp); err != nil {
			return fmt.Errorf("insert snapshot event: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit snapshot transaction: %w", err)
	}
	return nil
}

func (s *sqliteStore) ListNodes(ctx context.Context, clusterID string) ([]types.Node, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name, status, roles, version, cpu_capacity, memory_capacity, ready
		FROM snapshot_nodes WHERE cluster_id = ? ORDER BY name`, clusterID)
	if err != nil {
		return nil, fmt.Errorf("list snapshot nodes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	nodes := make([]types.Node, 0)
	for rows.Next() {
		var node types.Node
		var roles string
		var ready int
		if err := rows.Scan(&node.Name, &node.Status, &roles, &node.Version, &node.CPUCapacity, &node.MemoryCapacity, &ready); err != nil {
			return nil, fmt.Errorf("scan snapshot node: %w", err)
		}
		if err := json.Unmarshal([]byte(roles), &node.Roles); err != nil {
			return nil, fmt.Errorf("decode snapshot node roles: %w", err)
		}
		node.Ready = ready == 1
		nodes = append(nodes, node)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot nodes: %w", err)
	}
	return nodes, nil
}

func (s *sqliteStore) ListPods(ctx context.Context, clusterID, namespace string) ([]types.Pod, error) {
	query := `
		SELECT name, namespace, phase, node_name, restart_count, ready, start_time,
		       security_context_known, privileged, run_as_non_root, read_only_root_filesystem,
		       allows_privilege_escalation, capabilities_dropped_all, host_network, host_pid, host_ipc
		FROM snapshot_pods WHERE cluster_id = ?`
	args := []any{clusterID}
	if namespace != "" {
		query += " AND namespace = ?"
		args = append(args, namespace)
	}
	query += " ORDER BY namespace, name"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list snapshot pods: %w", err)
	}
	defer func() { _ = rows.Close() }()

	pods := make([]types.Pod, 0)
	for rows.Next() {
		var pod types.Pod
		var ready, known, privileged, nonRoot, readOnly, privilegeEscalation, droppedAll, hostNetwork, hostPID, hostIPC int
		if err := rows.Scan(
			&pod.Name, &pod.Namespace, &pod.Phase, &pod.NodeName, &pod.RestartCount, &ready, &pod.StartTime,
			&known, &privileged, &nonRoot, &readOnly, &privilegeEscalation, &droppedAll,
			&hostNetwork, &hostPID, &hostIPC,
		); err != nil {
			return nil, fmt.Errorf("scan snapshot pod: %w", err)
		}
		pod.Ready = ready == 1
		pod.SecurityContextKnown = known == 1
		pod.Privileged = privileged == 1
		pod.RunAsNonRoot = nonRoot == 1
		pod.ReadOnlyRootFilesystem = readOnly == 1
		pod.AllowsPrivilegeEscalation = privilegeEscalation == 1
		pod.CapabilitiesDroppedAll = droppedAll == 1
		pod.HostNetwork = hostNetwork == 1
		pod.HostPID = hostPID == 1
		pod.HostIPC = hostIPC == 1
		pods = append(pods, pod)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot pods: %w", err)
	}
	return pods, nil
}

func (s *sqliteStore) ListServices(ctx context.Context, clusterID, namespace string) ([]types.Service, error) {
	query := `
		SELECT name, namespace, type, cluster_ip, external_ips, ports, age
		FROM snapshot_services WHERE cluster_id = ?`
	args := []any{clusterID}
	if namespace != "" {
		query += " AND namespace = ?"
		args = append(args, namespace)
	}
	query += " ORDER BY namespace, name"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list snapshot services: %w", err)
	}
	defer func() { _ = rows.Close() }()

	services := make([]types.Service, 0)
	for rows.Next() {
		var service types.Service
		var externalIPs, ports string
		if err := rows.Scan(&service.Name, &service.Namespace, &service.Type, &service.ClusterIP, &externalIPs, &ports, &service.Age); err != nil {
			return nil, fmt.Errorf("scan snapshot service: %w", err)
		}
		if err := json.Unmarshal([]byte(externalIPs), &service.ExternalIPs); err != nil {
			return nil, fmt.Errorf("decode service external IPs: %w", err)
		}
		if err := json.Unmarshal([]byte(ports), &service.Ports); err != nil {
			return nil, fmt.Errorf("decode service ports: %w", err)
		}
		services = append(services, service)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot services: %w", err)
	}
	return services, nil
}

func (s *sqliteStore) ListDeployments(ctx context.Context, clusterID, namespace string) ([]types.Deployment, error) {
	query := `
		SELECT name, namespace, ready_replicas, desired_replicas,
		       updated_replicas, available_replicas, age, config_hash, images
		FROM snapshot_deployments WHERE cluster_id = ?`
	args := []any{clusterID}
	if namespace != "" {
		query += " AND namespace = ?"
		args = append(args, namespace)
	}
	query += " ORDER BY namespace, name"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list snapshot deployments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	deployments := make([]types.Deployment, 0)
	for rows.Next() {
		var deployment types.Deployment
		var images string
		if err := rows.Scan(
			&deployment.Name,
			&deployment.Namespace,
			&deployment.ReadyReplicas,
			&deployment.DesiredReplicas,
			&deployment.UpdatedReplicas,
			&deployment.AvailableReplicas,
			&deployment.Age,
			&deployment.ConfigHash,
			&images,
		); err != nil {
			return nil, fmt.Errorf("scan snapshot deployment: %w", err)
		}
		if err := json.Unmarshal([]byte(images), &deployment.Images); err != nil {
			return nil, fmt.Errorf("decode deployment images: %w", err)
		}
		deployments = append(deployments, deployment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot deployments: %w", err)
	}
	return deployments, nil
}

func (s *sqliteStore) ListEvents(ctx context.Context, clusterID, namespace string) ([]types.Event, error) {
	query := `
		SELECT namespace, reason, message, type, involved_object, count, last_timestamp
		FROM snapshot_events WHERE cluster_id = ?`
	args := []any{clusterID}
	if namespace != "" {
		query += " AND namespace = ?"
		args = append(args, namespace)
	}
	query += " ORDER BY sequence"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list snapshot events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	events := make([]types.Event, 0)
	for rows.Next() {
		event := types.Event{ClusterID: clusterID}
		if err := rows.Scan(&event.Namespace, &event.Reason, &event.Message, &event.Type, &event.InvolvedObject, &event.Count, &event.LastTimestamp); err != nil {
			return nil, fmt.Errorf("scan snapshot event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot events: %w", err)
	}
	return events, nil
}

func (s *sqliteStore) ListNamespaces(ctx context.Context, clusterID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT namespace FROM (
			SELECT name AS namespace FROM snapshot_namespaces WHERE cluster_id = ?
			UNION
			SELECT namespace FROM snapshot_pods WHERE cluster_id = ?
			UNION SELECT namespace FROM snapshot_services WHERE cluster_id = ?
			UNION SELECT namespace FROM snapshot_deployments WHERE cluster_id = ?
			UNION SELECT namespace FROM snapshot_events WHERE cluster_id = ?
		) WHERE namespace != '' ORDER BY namespace`, clusterID, clusterID, clusterID, clusterID, clusterID)
	if err != nil {
		return nil, fmt.Errorf("list snapshot namespaces: %w", err)
	}
	defer func() { _ = rows.Close() }()

	namespaces := make([]string, 0)
	for rows.Next() {
		var namespace string
		if err := rows.Scan(&namespace); err != nil {
			return nil, fmt.Errorf("scan snapshot namespace: %w", err)
		}
		namespaces = append(namespaces, namespace)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot namespaces: %w", err)
	}
	return namespaces, nil
}

func (s *sqliteStore) ListNamespaceConfigs(ctx context.Context, clusterID string) ([]types.Namespace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT name, labels FROM snapshot_namespaces WHERE cluster_id = ? ORDER BY name`, clusterID)
	if err != nil {
		return nil, fmt.Errorf("list snapshot namespace configs: %w", err)
	}
	defer rows.Close()

	namespaces := make([]types.Namespace, 0)
	for rows.Next() {
		var namespace types.Namespace
		var labels string
		if err := rows.Scan(&namespace.Name, &labels); err != nil {
			return nil, fmt.Errorf("scan snapshot namespace config: %w", err)
		}
		if err := json.Unmarshal([]byte(labels), &namespace.Labels); err != nil {
			return nil, fmt.Errorf("decode snapshot namespace labels: %w", err)
		}
		namespaces = append(namespaces, namespace)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list snapshot namespace configs: %w", err)
	}
	return namespaces, nil
}

func (s *sqliteStore) AppendEvent(ctx context.Context, event types.OperationalEvent) (bool, error) {
	details := event.Details
	if details == nil {
		details = map[string]string{}
	}
	detailsJSON, err := json.Marshal(details)
	if err != nil {
		return false, fmt.Errorf("encode event details: %w", err)
	}
	var dedupeKey any
	if event.DedupeKey != "" {
		dedupeKey = event.DedupeKey
	}

	result, err := s.db.ExecContext(ctx, `
		INSERT INTO operational_events (tenant_id, cluster_id, kind, message, details, occurred_at, dedupe_key)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (cluster_id, kind, dedupe_key) DO NOTHING`,
		normalizeTenantID(event.TenantID), event.ClusterID, string(event.Kind), event.Message,
		string(detailsJSON), event.OccurredAt.UTC(), dedupeKey)
	if err != nil {
		return false, fmt.Errorf("append event: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read affected rows: %w", err)
	}
	return affected > 0, nil
}

func (s *sqliteStore) ListTimelineEvents(ctx context.Context, filter EventFilter) (EventPage, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultEventPageLimit
	}
	if limit > maxEventPageLimit {
		limit = maxEventPageLimit
	}

	query := `
		SELECT id, tenant_id, cluster_id, kind, message, details, occurred_at
		FROM operational_events WHERE 1 = 1`
	args := []any{}
	if filter.TenantID != "" {
		query += " AND tenant_id = ?"
		args = append(args, normalizeTenantID(filter.TenantID))
	}
	if filter.ClusterID != "" {
		query += " AND cluster_id = ?"
		args = append(args, filter.ClusterID)
	}
	if filter.Since != nil {
		query += " AND occurred_at >= ?"
		args = append(args, filter.Since.UTC())
	}
	if filter.Until != nil {
		query += " AND occurred_at < ?"
		args = append(args, filter.Until.UTC())
	}
	if filter.Before > 0 {
		cursorQuery := "SELECT occurred_at FROM operational_events WHERE id = ?"
		cursorArgs := []any{filter.Before}
		if filter.TenantID != "" {
			cursorQuery += " AND tenant_id = ?"
			cursorArgs = append(cursorArgs, normalizeTenantID(filter.TenantID))
		}
		var cursorTime time.Time
		err := s.db.QueryRowContext(ctx, cursorQuery, cursorArgs...).Scan(&cursorTime)
		if errors.Is(err, sql.ErrNoRows) {
			return EventPage{Events: []types.OperationalEvent{}}, nil
		}
		if err != nil {
			return EventPage{}, fmt.Errorf("resolve timeline cursor: %w", err)
		}
		query += " AND (occurred_at < ? OR (occurred_at = ? AND id < ?))"
		args = append(args, cursorTime.UTC(), cursorTime.UTC(), filter.Before)
	}
	query += " ORDER BY occurred_at DESC, id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return EventPage{}, fmt.Errorf("list timeline events: %w", err)
	}
	defer rows.Close()

	events := make([]types.OperationalEvent, 0, limit)
	for rows.Next() {
		event, err := scanTimelineEvent(rows)
		if err != nil {
			return EventPage{}, fmt.Errorf("scan timeline event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return EventPage{}, fmt.Errorf("list timeline events: %w", err)
	}

	var nextCursor int64
	if len(events) > limit {
		events = events[:limit]
		nextCursor = events[limit-1].ID
	}
	return EventPage{Events: events, NextCursor: nextCursor}, nil
}

// pruneBatchSize bounds every DELETE issued by the retention pruners so a
// first-run backlog cannot hold the single SQLite connection — and every API
// read queued behind it — for the duration of one unbounded delete.
const pruneBatchSize = 500

func (s *sqliteStore) PruneEventsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	var removed int64
	for {
		result, err := s.db.ExecContext(ctx, `
			DELETE FROM operational_events
			WHERE id IN (
				SELECT id FROM operational_events
				WHERE occurred_at < ?
				LIMIT ?
			)`, cutoff.UTC(), pruneBatchSize)
		if err != nil {
			return removed, fmt.Errorf("prune events: %w", err)
		}
		batch, err := result.RowsAffected()
		if err != nil {
			return removed, fmt.Errorf("read affected rows: %w", err)
		}
		removed += batch
		if batch < pruneBatchSize {
			return removed, nil
		}
	}
}

func (s *sqliteStore) CreateUser(ctx context.Context, user types.User) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, username, email, password_hash, role, disabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID,
		user.Username,
		user.Email,
		user.PasswordHash,
		user.Role,
		boolInt(user.Disabled),
		user.CreatedAt,
		user.UpdatedAt,
	)
	if isUniqueViolation(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (s *sqliteStore) GetUserByID(ctx context.Context, id string) (types.User, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, username, email, password_hash, role, disabled, created_at, updated_at
		FROM users WHERE id = ?`, id)
	return scanUser(row)
}

func (s *sqliteStore) GetUserByUsername(ctx context.Context, username string) (types.User, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, username, email, password_hash, role, disabled, created_at, updated_at
		FROM users WHERE username = ?`, username)
	return scanUser(row)
}

func (s *sqliteStore) ListUsers(ctx context.Context) ([]types.User, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, username, email, password_hash, role, disabled, created_at, updated_at
		FROM users ORDER BY created_at, username`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]types.User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

func (s *sqliteStore) UpdateUser(ctx context.Context, id string, role types.Role, disabled *bool) error {
	keepsAdmin := func(current types.Role, currentlyDisabled bool) bool {
		if role != "" {
			current = role
		}
		if disabled != nil {
			currentlyDisabled = *disabled
		}
		return current == types.RoleAdmin && !currentlyDisabled
	}
	return s.withLastAdminGuard(ctx, id, keepsAdmin, func(tx *sql.Tx) error {
		var disabledValue any
		if disabled != nil {
			disabledValue = boolInt(*disabled)
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE users
			SET role = COALESCE(NULLIF(?, ''), role), disabled = COALESCE(?, disabled), updated_at = ?
			WHERE id = ?`,
			string(role), disabledValue, time.Now().UTC(), id)
		if err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		if err := requireAffectedRow(result); err != nil {
			return err
		}
		if disabled == nil || !*disabled {
			return nil
		}
		// Otherwise enabling the account later would revive old sessions.
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return fmt.Errorf("delete sessions of disabled user: %w", err)
		}
		return nil
	})
}

func (s *sqliteStore) DeleteUser(ctx context.Context, id string) error {
	removed := func(types.Role, bool) bool { return false }
	return s.withLastAdminGuard(ctx, id, removed, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		return requireAffectedRow(result)
	})
}

// ResetUserPassword replaces the user's password hash and deletes all of
// that user's sessions inside a single transaction. Running both together
// guarantees the password changes and every session that could still be
// authenticated with the old password dies atomically: a failure leaves the
// old password and old sessions in force rather than a new password with
// live sessions.
func (s *sqliteStore) ResetUserPassword(ctx context.Context, id, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, time.Now().UTC(), id)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("delete sessions for user: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// withLastAdminGuard runs mutate inside a transaction that first checks
// whether id currently is an enabled admin and, if so, whether staysAdmin says
// it remains one, given its current role and disabled state. If it does not,
// the guard requires at least one other enabled admin, returning
// ErrLastAdmin otherwise. The check and mutation run in a single
// transaction so concurrent requests cannot race past the check together
// and leave the hub with zero enabled admins.
func (s *sqliteStore) withLastAdminGuard(ctx context.Context, id string, staysAdmin func(role types.Role, disabled bool) bool, mutate func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var currentRole string
	var currentDisabled int
	err = tx.QueryRowContext(ctx, `SELECT role, disabled FROM users WHERE id = ?`, id).Scan(&currentRole, &currentDisabled)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("look up user for last-admin guard: %w", err)
	}

	wasEnabledAdmin := currentRole == string(types.RoleAdmin) && currentDisabled == 0
	if wasEnabledAdmin && !staysAdmin(types.Role(currentRole), currentDisabled != 0) {
		var enabledAdmins int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM users WHERE role = ? AND disabled = 0`, types.RoleAdmin).Scan(&enabledAdmins); err != nil {
			return fmt.Errorf("count enabled admins: %w", err)
		}
		if enabledAdmins <= 1 {
			return ErrLastAdmin
		}
	}

	if err := mutate(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func (s *sqliteStore) CreateSession(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)`, tokenHash, userID, time.Now().UTC(), expiresAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *sqliteStore) GetSessionUser(ctx context.Context, tokenHash string, now time.Time) (types.User, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.email, u.password_hash, u.role, u.disabled, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, now)
	user, err := scanUser(row)
	if errors.Is(err, ErrNotFound) {
		return types.User{}, ErrNotFound
	}
	if err != nil {
		return types.User{}, fmt.Errorf("get session user: %w", err)
	}
	return user, nil
}

func (s *sqliteStore) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *sqliteStore) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	for {
		result, err := s.db.ExecContext(ctx, `
			DELETE FROM sessions
			WHERE token_hash IN (
				SELECT token_hash FROM sessions
				WHERE expires_at <= ?
				LIMIT ?
			)`, now, pruneBatchSize)
		if err != nil {
			return fmt.Errorf("delete expired sessions: %w", err)
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("read affected rows: %w", err)
		}
		if removed < pruneBatchSize {
			return nil
		}
	}
}

func (s *sqliteStore) RecordAuditEvent(ctx context.Context, event types.AuditEvent) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_events (
			id, occurred_at, actor_user_id, actor_username, actor_role,
			action, target_type, target_id, outcome, details, source_ip
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID,
		event.OccurredAt,
		event.ActorUserID,
		event.ActorUsername,
		event.ActorRole,
		event.Action,
		event.TargetType,
		event.TargetID,
		event.Outcome,
		event.Details,
		event.SourceIP,
	)
	if err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return nil
}

func (s *sqliteStore) ListAuditEvents(ctx context.Context, limit int) ([]types.AuditEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, occurred_at, actor_user_id, actor_username, actor_role,
		       action, target_type, target_id, outcome, details, source_ip
		FROM audit_events
		ORDER BY occurred_at DESC, id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	events := make([]types.AuditEvent, 0)
	for rows.Next() {
		var event types.AuditEvent
		if err := rows.Scan(
			&event.ID,
			&event.OccurredAt,
			&event.ActorUserID,
			&event.ActorUsername,
			&event.ActorRole,
			&event.Action,
			&event.TargetType,
			&event.TargetID,
			&event.Outcome,
			&event.Details,
			&event.SourceIP,
		); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	return events, nil
}

func (s *sqliteStore) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get setting: %w", err)
	}
	return value, true, nil
}

func (s *sqliteStore) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("set setting: %w", err)
	}
	return nil
}

func scanUser(scanner clusterScanner) (types.User, error) {
	var user types.User
	var disabled int
	if err := scanner.Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&disabled,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return types.User{}, ErrNotFound
		}
		return types.User{}, err
	}
	user.Disabled = disabled == 1
	return user, nil
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// Ping verifies the SQLite connection is usable by running a trivial query
// bounded by ctx. PingContext alone can succeed against a pooled connection
// that is no longer usable, so a real query is issued.
func (s *sqliteStore) Ping(ctx context.Context) error {
	var result int
	if err := s.db.QueryRowContext(ctx, "SELECT 1").Scan(&result); err != nil {
		return fmt.Errorf("ping sqlite database: %w", err)
	}
	return nil
}

func (s *sqliteStore) Close() error {
	return s.db.Close()
}

type clusterScanner interface {
	Scan(dest ...any) error
}

func scanCluster(scanner clusterScanner) (types.Cluster, error) {
	var cluster types.Cluster
	var labels string
	if err := scanner.Scan(
		&cluster.ID,
		&cluster.TenantID,
		&cluster.Name,
		&cluster.Health,
		&cluster.Version,
		&cluster.AgentVersion,
		&cluster.NodeCount,
		&cluster.PodCount,
		&cluster.RegisteredAt,
		&cluster.LastHeartbeat,
		&labels,
	); err != nil {
		return types.Cluster{}, err
	}
	if cluster.TenantID == DefaultTenantID {
		cluster.TenantID = ""
	}
	if err := json.Unmarshal([]byte(labels), &cluster.Labels); err != nil {
		return types.Cluster{}, fmt.Errorf("decode cluster labels: %w", err)
	}
	return cluster, nil
}

func scanTimelineEvent(scanner clusterScanner) (types.OperationalEvent, error) {
	var event types.OperationalEvent
	var kind, details string
	if err := scanner.Scan(
		&event.ID,
		&event.TenantID,
		&event.ClusterID,
		&kind,
		&event.Message,
		&details,
		&event.OccurredAt,
	); err != nil {
		return types.OperationalEvent{}, err
	}
	event.Kind = types.OperationalEventKind(kind)
	event.OccurredAt = event.OccurredAt.UTC()
	if err := json.Unmarshal([]byte(details), &event.Details); err != nil {
		return types.OperationalEvent{}, fmt.Errorf("decode event details: %w", err)
	}
	return event, nil
}

func normalizeTenantID(tenantID string) string {
	if tenantID == "" {
		return DefaultTenantID
	}
	return tenantID
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var (
			cid        int
			name       string
			columnType string
			notNull    int
			defaultVal sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultVal, &primaryKey); err != nil {
			_ = rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func requireAffectedRow(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read affected rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return make([]T, 0)
	}
	return values
}
