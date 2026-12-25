// Command agent runs the kfleet agent daemon.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/agent/collector"
	"github.com/1solomonwakhungu/kfleet/internal/agent/config"
	"github.com/1solomonwakhungu/kfleet/internal/agent/health"
	"github.com/1solomonwakhungu/kfleet/internal/agent/hubcontact"
	"github.com/1solomonwakhungu/kfleet/internal/agent/logs"
	"github.com/1solomonwakhungu/kfleet/internal/agent/registrar"
	"github.com/1solomonwakhungu/kfleet/internal/agent/reporter"
)

const (
	heartbeatInterval = 15 * time.Second
	deregisterTimeout = 5 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid agent configuration; the agent cannot start", "error", err)
		fmt.Fprintf(os.Stderr, "kfleet agent configuration error: %v\n", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel(cfg.LogLevel),
	}))
	slog.SetDefault(logger)

	clusterCollector, err := collector.New(cfg)
	if err != nil {
		logger.Error("failed to create Kubernetes collector", "error", err)
		os.Exit(1)
	}
	hubContact := hubcontact.NewTracker(3 * heartbeatInterval)
	agentRegistrar := registrar.New(cfg, cfg.ClusterLabels, hubContact)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	healthErrors := make(chan error, 1)
	go func() {
		healthErrors <- health.Serve(ctx, cfg.HealthAddress, hubContact)
	}()
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		run(ctx, cfg, heartbeatInterval, clusterCollector, agentRegistrar, hubContact, logger)
	}()

	select {
	case err := <-healthErrors:
		if err != nil {
			logger.Error("agent health server failed", "error", err)
			stop()
		}
		<-agentDone
		if err != nil {
			os.Exit(1)
		}
	case <-agentDone:
	}
}

func run(
	ctx context.Context,
	cfg *config.Config,
	heartbeatInterval time.Duration,
	clusterCollector *collector.Collector,
	agentRegistrar *registrar.Registrar,
	hubContact *hubcontact.Tracker,
	logger *slog.Logger,
) {
	backoff := registrar.NewBackoff()
	k8sVersion := ""
	if state, err := clusterCollector.Collect(ctx); err != nil {
		logger.Warn("failed to collect Kubernetes version before registration", "error", err)
	} else {
		k8sVersion = state.K8sVersion
	}

	delayBeforeRegister := false
	// The log channel is long-lived, so its dialer gets no request timeout;
	// it still trusts the configured hub CA bundle.
	logChannelClient := cfg.HubHTTPClient(0)
	for ctx.Err() == nil {
		if delayBeforeRegister && !waitForRetry(ctx, backoff.Next()) {
			break
		}
		registration, err := agentRegistrar.Register(ctx, k8sVersion)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logger.Error("agent registration failed", "error", err)
			delayBeforeRegister = true
			continue
		}
		backoff.Reset()
		if registration.Approved {
			logger.Info("agent registered", "cluster_id", registration.ClusterID)
		} else {
			logger.Info("pending approval", "cluster_id", registration.ClusterID, "tenant_id", cfg.TenantID)
		}

		reportCfg := *cfg
		reportCfg.HubToken = agentRegistrar.Token()
		clusterReporter := reporter.New(&reportCfg, hubContact)

		// The log channel is scoped to this registration: its token becomes
		// invalid as soon as the agent re-registers, so it is torn down
		// alongside the report loop.
		logCtx, stopLogs := context.WithCancel(ctx)
		logsDone := make(chan struct{})
		go func() {
			defer close(logsDone)
			logs.NewClient(
				cfg.HubURL,
				cfg.ClusterName,
				agentRegistrar.Token(),
				cfg.TenantID,
				logs.NewStreamer(clusterCollector.Clientset()),
				logger,
				logChannelClient,
			).Run(logCtx)
		}()

		stopped := runAgentLoop(ctx, heartbeatInterval, cfg.ReportInterval, clusterCollector, clusterReporter, agentRegistrar, logger)
		stopLogs()
		<-logsDone
		if stopped {
			break
		}
		delayBeforeRegister = true
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), deregisterTimeout)
	defer cancel()
	if err := agentRegistrar.Deregister(shutdownCtx); err != nil {
		logger.Warn("failed to deregister agent", "error", err)
	}
}

// runAgentLoop returns true when the root context is cancelled and false when
// registration should be repeated because the hub rejected the agent's token or
// approved a pending agent.
//
// After any other failed heartbeat the agent keeps its token and tries again. A
// new registration would need the registration token, which may have changed
// since.
//
// While the agent cannot read its cluster it sends no heartbeats, so the hub
// marks the cluster unreachable instead of showing the last snapshot as
// current. It retries at every heartbeat until the cluster is readable again.
func runAgentLoop(
	ctx context.Context,
	heartbeatInterval time.Duration,
	reportInterval time.Duration,
	clusterCollector *collector.Collector,
	clusterReporter *reporter.Reporter,
	agentRegistrar *registrar.Registrar,
	logger *slog.Logger,
) bool {
	heartbeats := time.NewTicker(heartbeatInterval)
	reports := time.NewTicker(reportInterval)
	defer heartbeats.Stop()
	defer reports.Stop()
	readable := reportState(ctx, clusterCollector, clusterReporter, logger)
	hubAway := false
	for {
		select {
		case <-ctx.Done():
			return true
		case <-heartbeats.C:
			// A pending agent keeps asking, or it would miss its approval.
			if !readable && agentRegistrar.Approved() {
				readable = reportState(ctx, clusterCollector, clusterReporter, logger)
				continue
			}
			reregister, err := agentRegistrar.Heartbeat(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return true
				}
				if errors.Is(err, registrar.ErrTokenRejected) {
					logger.Error("agent heartbeat failed; re-registering", "error", err)
					return false
				}
				logger.Error("agent heartbeat failed", "error", err)
				hubAway = true
				continue
			}
			if reregister {
				logger.Info("agent approved by hub; re-registering")
				return false
			}
			if hubAway {
				// The hub may show the cluster as unreachable until it reports.
				hubAway = false
				readable = reportState(ctx, clusterCollector, clusterReporter, logger)
			}
		case <-reports.C:
			readable = reportState(ctx, clusterCollector, clusterReporter, logger)
		}
	}
}

// reportState sends a snapshot to the hub. It returns false when the agent
// could not read the cluster.
func reportState(
	ctx context.Context,
	clusterCollector *collector.Collector,
	clusterReporter *reporter.Reporter,
	logger *slog.Logger,
) bool {
	state, err := clusterCollector.Collect(ctx)
	if err != nil {
		logger.Error("failed to collect cluster state", "error", err)
		return false
	}
	if err := clusterReporter.Report(ctx, state); err != nil {
		logger.Error("failed to report cluster state", "error", err)
		return true
	}
	logger.Debug("cluster state reported")
	return true
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func logLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
