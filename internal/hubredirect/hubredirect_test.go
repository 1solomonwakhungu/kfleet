package hubredirect

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func chain(urls ...string) (*http.Request, []*http.Request) {
	requests := make([]*http.Request, 0, len(urls))
	for _, address := range urls {
		requests = append(requests, httptest.NewRequest(http.MethodGet, address, nil))
	}
	return requests[len(requests)-1], requests[:len(requests)-1]
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name    string
		urls    []string
		allowed bool
	}{
		{"another path", []string{"https://hub.test/a", "https://hub.test/b"}, true},
		{"explicit default port", []string{"https://hub.test/a", "https://hub.test:443/a"}, true},
		{"letter case", []string{"https://hub.test/a", "https://HUB.test/a"}, true},
		{"same custom port", []string{"http://hub.test:8080/a", "http://hub.test:8080/b"}, true},
		{"HTTPS enforced by an ingress", []string{"http://hub.test/a", "https://hub.test/a"}, true},
		{"another host", []string{"https://hub.test/a", "https://other.test/a"}, false},
		{"a subdomain", []string{"https://hub.test/a", "https://sub.hub.test/a"}, false},
		{"another port", []string{"https://hub.test/a", "https://hub.test:8443/a"}, false},
		{"HTTPS on a custom port", []string{"http://hub.test/a", "https://hub.test:8443/a"}, false},
		{"HTTPS from a custom port", []string{"http://hub.test:8080/a", "https://hub.test/a"}, false},
		{"HTTPS to HTTP", []string{"https://hub.test/a", "http://hub.test/a"}, false},
		{"IPv6 port", []string{"http://[::1]:8080/a", "http://[::1]:9090/a"}, false},
		{"HTTPS first, then another host", []string{"http://hub.test/a", "https://hub.test/a", "https://other.test/a"}, false},
		{"HTTPS first, then back to HTTP", []string{"http://hub.test/a", "https://hub.test/a", "http://hub.test/a"}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := Check(chain(test.urls...)); (err == nil) != test.allowed {
				t.Errorf("Check() error = %v, want allowed = %t", err, test.allowed)
			}
		})
	}
}

func TestCheckStopsARedirectLoop(t *testing.T) {
	urls := make([]string, maxRedirects+1)
	for i := range urls {
		urls[i] = "https://hub.test/loop"
	}
	if err := Check(chain(urls...)); err == nil || !strings.Contains(err.Error(), "10 redirects") {
		t.Errorf("Check() error = %v, want the redirect limit", err)
	}
}

func TestCheckDoesNotSuggestLeavingHTTPS(t *testing.T) {
	err := Check(chain("https://hub.test/a", "http://hub.test/a"))
	if err == nil || !strings.Contains(err.Error(), "http://hub.test") || strings.Contains(err.Error(), "set KFLEET_HUB_URL") {
		t.Errorf("Check() error = %v, want it to name the address without suggesting it", err)
	}
}
