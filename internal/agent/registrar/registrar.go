// Package registrar manages agent registration and lifecycle calls to the hub.
package registrar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/agent/config"
	"github.com/1solomonwakhungu/kfleet/internal/agent/hubcontact"
	"github.com/1solomonwakhungu/kfleet/internal/agent/huberrors"
	"github.com/1solomonwakhungu/kfleet/internal/version"
)

const requestTimeout = 10 * time.Second

// ErrTokenRejected means that the hub does not accept the agent token, for
// example because the cluster was removed. The agent has to register again.
var ErrTokenRejected = errors.New("hub rejected the agent token")

// Registrar communicates with the hub's agent lifecycle API.
type Registrar struct {
	hubURL            string
	registrationToken string
	token             string
	clusterName       string
	agentVersion      string
	tenantID          string
	labels            map[string]string
	client            *http.Client
	// contact records successful hub calls for the readiness probe. It may
	// be nil, in which case nothing is recorded.
	contact *hubcontact.Tracker

	mu       sync.Mutex // guards approved; lifecycle calls otherwise run on the single run-loop goroutine
	approved bool
}

// RegisterRequest is sent to register or re-register an agent.
type RegisterRequest struct {
	ClusterName  string            `json:"clusterName"`
	Labels       map[string]string `json:"labels"`
	AgentVersion string            `json:"agentVersion"`
	K8sVersion   string            `json:"k8sVersion"`
	// ExistingAgentToken proves this agent still holds the cluster's
	// current agent credential when re-registering an already registered
	// cluster name. It is omitted on a cluster's first registration, which
	// has no per-agent token to present yet.
	ExistingAgentToken string `json:"existingAgentToken,omitempty"`
}

// RegisterResponse describes the hub's registration decision and the
// approval status carried by the heartbeat response.
type RegisterResponse struct {
	ClusterID string `json:"clusterId"`
	Approved  bool   `json:"approved"`
}

// New constructs a registrar from agent configuration. contact, when
// non-nil, is marked on every successful registration and heartbeat.
func New(cfg *config.Config, labels map[string]string, contact *hubcontact.Tracker) *Registrar {
	return &Registrar{
		hubURL:            strings.TrimRight(cfg.HubURL, "/"),
		registrationToken: cfg.HubToken,
		token:             cfg.HubToken,
		clusterName:       cfg.ClusterName,
		agentVersion:      version.String(),
		tenantID:          cfg.TenantID,
		labels:            labels,
		client:            cfg.HubHTTPClient(requestTimeout),
		contact:           contact,
	}
}

// Register registers the agent. HTTP 200 means approved and HTTP 202 means pending.
func (r *Registrar) Register(ctx context.Context, k8sVersion string) (*RegisterResponse, error) {
	payload := RegisterRequest{
		ClusterName:  r.clusterName,
		Labels:       r.labels,
		AgentVersion: r.agentVersion,
		K8sVersion:   k8sVersion,
	}
	// Re-registration must prove the cluster's current agent credential.
	// The token differs from the registration token only after a successful
	// registration handed out a per-agent token, so the first registration
	// omits the field.
	if r.token != r.registrationToken {
		payload.ExistingAgentToken = r.token
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode registration request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.hubURL+"/api/v1/agents/register", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create registration request: %w", err)
	}
	r.setHeaders(request, true, r.registrationToken)
	response, err := r.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("register agent: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusUnauthorized {
		return nil, errors.New(huberrors.WithDetail("hub rejected agent token", response))
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAccepted && response.StatusCode != http.StatusCreated {
		return nil, errors.New(huberrors.WithDetail(fmt.Sprintf("hub returned registration status %s", response.Status), response))
	}

	var result struct {
		RegisterResponse
		Token string `json:"token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode registration response: %w", err)
	}
	if result.ClusterID == "" {
		return nil, errors.New("hub returned an empty cluster ID")
	}
	if result.Token != "" {
		r.token = result.Token
	}
	result.Approved = response.StatusCode == http.StatusOK
	r.setApproved(result.Approved)
	r.contact.MarkRegistered()
	return &result.RegisterResponse, nil
}

// Heartbeat tells the hub that the agent process remains reachable. It
// reports whether the hub approved the agent since the last registration,
// so a pending agent can re-register as soon as an operator approves it.
// The signal fires at most once per approval transition.
func (r *Registrar) Heartbeat(ctx context.Context) (bool, error) {
	approved, err := r.postLifecycle(ctx, "heartbeat")
	if err != nil {
		return false, err
	}
	r.contact.MarkContact()
	r.mu.Lock()
	defer r.mu.Unlock()
	reregister := approved && !r.approved
	if approved {
		r.approved = true
	}
	return reregister, nil
}

// Deregister marks the agent unreachable during graceful shutdown.
func (r *Registrar) Deregister(ctx context.Context) error {
	_, err := r.postLifecycle(ctx, "deregister")
	return err
}

// Token returns the current agent token, including one rotated during registration.
func (r *Registrar) Token() string {
	return r.token
}

// Approved reports whether the hub has approved the agent.
func (r *Registrar) Approved() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.approved
}

func (r *Registrar) setApproved(approved bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.approved = approved
}

// postLifecycle posts a lifecycle action and reports whether the hub's
// response marks the agent approved. Only the heartbeat response carries
// that status; other actions always report false.
func (r *Registrar) postLifecycle(ctx context.Context, action string) (bool, error) {
	endpoint := r.hubURL + "/api/v1/agents/" + url.PathEscape(r.clusterName) + "/" + action
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return false, fmt.Errorf("create agent %s request: %w", action, err)
	}
	r.setHeaders(request, false, r.token)
	response, err := r.client.Do(request)
	if err != nil {
		return false, fmt.Errorf("send agent %s: %w", action, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusUnauthorized {
		return false, fmt.Errorf("%w: %s", ErrTokenRejected, huberrors.WithDetail(fmt.Sprintf("%s status %s", action, response.Status), response))
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return false, errors.New(huberrors.WithDetail(fmt.Sprintf("hub returned %s status %s", action, response.Status), response))
	}
	if action != "heartbeat" {
		_, _ = io.Copy(io.Discard, response.Body)
		return false, nil
	}
	var status RegisterResponse
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("decode agent heartbeat response: %w", err)
	}
	return status.Approved, nil
}

func (r *Registrar) setHeaders(request *http.Request, jsonBody bool, token string) {
	if jsonBody {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if r.tenantID != "" {
		request.Header.Set("X-Kfleet-Tenant-ID", r.tenantID)
	}
}
