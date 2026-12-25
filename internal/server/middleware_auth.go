package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/1solomonwakhungu/kfleet/internal/auth"
	"github.com/1solomonwakhungu/kfleet/internal/store"
	"github.com/1solomonwakhungu/kfleet/pkg/api"
	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

const sessionCookieName = "kfleet_session"
const csrfHeaderName = "X-Kfleet-CSRF"

// streamSessionCheckInterval bounds how long a live stream can outlast the
// session that opened it.
const streamSessionCheckInterval = 5 * time.Second

func (s *Server) setSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.cfg.SessionCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SessionCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// requireAuth wraps next so it only runs for requests carrying a valid,
// unexpired session cookie for an enabled user. The authenticated user is
// attached to the request context for downstream handlers.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.DemoMode && !mutationRequest(r) {
			user := types.User{
				ID:       "demo-read-only",
				Username: "public-demo",
				Email:    "public-demo@invalid",
				Role:     types.RoleReadOnly,
			}
			next(w, r.WithContext(withAuthenticatedUser(r.Context(), user)))
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			api.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		user, err := s.store.GetSessionUser(r.Context(), auth.HashToken(cookie.Value), time.Now().UTC())
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				s.logger.Error("failed to validate session", "error", err)
			}
			s.clearSessionCookie(w)
			api.WriteError(w, http.StatusUnauthorized, "session is invalid or has expired")
			return
		}
		if user.Disabled {
			s.clearSessionCookie(w)
			api.WriteError(w, http.StatusUnauthorized, "account is disabled")
			return
		}
		if mutationRequest(r) && r.Header.Get(csrfHeaderName) != "1" {
			s.recordAudit(
				r.Context(),
				r,
				auditActorFromUser(user),
				"authorization.csrf_denied",
				"http_route",
				r.Method+" "+r.URL.Path,
				types.AuditFailure,
				"missing or invalid CSRF header",
			)
			api.WriteError(w, http.StatusForbidden, "CSRF validation failed")
			return
		}

		next(w, r.WithContext(withAuthenticatedUser(r.Context(), user)))
	}
}

// requireAuthStream wraps a long-lived handler with requireAuth and ends the
// request once the session is signed out, expired, or belongs to a user who
// was disabled or deleted. Without it a stream outlives the access it was
// opened with, because requireAuth only runs when a request starts.
func (s *Server) requireAuthStream(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.DemoMode {
			next(w, r)
			return
		}
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			api.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go s.cancelWhenSessionEnds(ctx, cancel, auth.HashToken(cookie.Value))
		next(w, r.WithContext(ctx))
	})
}

func (s *Server) cancelWhenSessionEnds(ctx context.Context, cancel context.CancelFunc, tokenHash string) {
	ticker := time.NewTicker(streamSessionCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			user, err := s.store.GetSessionUser(ctx, tokenHash, time.Now().UTC())
			if errors.Is(err, store.ErrNotFound) || (err == nil && user.Disabled) {
				cancel()
				return
			}
			// A database hiccup says nothing about the session, so the
			// stream stays open and the next tick checks again.
			if err != nil && ctx.Err() == nil {
				s.logger.Warn("failed to recheck the session of a live stream", "error", err)
			}
		}
	}
}

// requireRole wraps next with requireAuth and additionally rejects
// authenticated users whose role does not meet the minimum privilege level.
func (s *Server) requireRole(minimum types.Role, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user, ok := authenticatedUser(r.Context())
		if !ok || !auth.HasAtLeast(user.Role, minimum) {
			if ok {
				s.recordAudit(
					r.Context(),
					r,
					auditActorFromUser(user),
					"authorization.role_denied",
					"http_route",
					r.Method+" "+r.URL.Path,
					types.AuditFailure,
					"required_role="+string(minimum),
				)
			}
			api.WriteError(w, http.StatusForbidden, "this action requires the "+string(minimum)+" role")
			return
		}
		next(w, r)
	})
}

func mutationRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}
