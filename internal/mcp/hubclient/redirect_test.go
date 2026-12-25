package hubclient

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

const hubPassword = "correct-password"

// recordingTransport answers for the hub and records every request, so a test
// can see what would have been sent to another address.
type recordingTransport struct {
	redirectPath string
	status       int
	location     string
	sent         []string
}

func (r *recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	body := ""
	if request.Body != nil {
		data, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		body = string(data)
	}
	origin := request.URL.Scheme + "://" + request.URL.Host
	r.sent = append(r.sent, origin+" "+body+" "+request.Header.Get("Cookie")+" "+request.Header.Get("Authorization"))

	response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: request, Body: io.NopCloser(strings.NewReader(`{"clusters":[]}`))}
	if strings.HasPrefix(r.location, origin+"/") {
		return response, nil
	}
	if request.URL.Path == r.redirectPath {
		response.StatusCode = r.status
		response.Header.Set("Location", r.location)
		return response, nil
	}
	if request.URL.Path == "/api/v1/auth/login" {
		response.Header.Set("Set-Cookie", "kfleet_session=session-secret; Path=/; HttpOnly")
	}
	return response, nil
}

func TestCredentialsStayWithTheHubOnRedirect(t *testing.T) {
	const login, clusters = "/api/v1/auth/login", "/api/v1/clusters"
	targets := []struct{ name, hub, target string }{
		{"another host", "https://hub.example.test", "https://other.example.test"},
		{"a subdomain", "https://hub.example.test", "https://sub.hub.example.test"},
		{"another port", "https://hub.example.test", "https://hub.example.test:8443"},
		{"from HTTPS to HTTP", "https://hub.example.test", "http://hub.example.test"},
		{"from HTTP to HTTPS on another port", "http://hub.example.test:8080", "https://hub.example.test:8443"},
		{"from HTTP to HTTPS on another host", "http://hub.example.test", "https://other.example.test"},
	}
	for _, target := range targets {
		for _, path := range []string{login, clusters} {
			for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
				t.Run(target.name+" "+path+" "+http.StatusText(status), func(t *testing.T) {
					transport := &recordingTransport{redirectPath: path, status: status, location: target.target + path}
					client, err := NewWithCredentials(target.hub, "reader", hubPassword)
					if err != nil {
						t.Fatal(err)
					}
					client.httpClient.Transport = transport

					_, err = client.ListClusters(context.Background())
					for _, sent := range transport.sent {
						if strings.HasPrefix(sent, target.target+" ") {
							t.Errorf("sent to the other address: %s", sent)
						}
					}
					if err == nil || !strings.Contains(err.Error(), target.target) {
						t.Errorf("error = %v, want it to name %s", err, target.target)
					}
					// Suggesting an unencrypted address would be bad advice.
					suggest := target.name != "from HTTPS to HTTP"
					if err != nil && strings.Contains(err.Error(), "set KFLEET_HUB_URL") != suggest {
						t.Errorf("error = %v, want it to suggest KFLEET_HUB_URL: %t", err, suggest)
					}
					if err != nil && (strings.Contains(err.Error(), hubPassword) || strings.Contains(err.Error(), "session-secret")) {
						t.Errorf("error contains a credential: %v", err)
					}
				})
			}
		}
	}
}

func TestTokenStaysWithTheHubOnRedirect(t *testing.T) {
	transport := &recordingTransport{redirectPath: "/api/v1/clusters", status: http.StatusFound, location: "https://hub.example.test:8443/api/v1/clusters"}
	client, err := New("https://hub.example.test", "token-secret")
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient.Transport = transport
	if _, err := client.ListClusters(context.Background()); err == nil || len(transport.sent) != 1 {
		t.Errorf("error = %v, sent = %q, want no request to the other port", err, transport.sent)
	}
}

// Without credentials there is nothing to protect.
func TestAnonymousRequestsFollowRedirects(t *testing.T) {
	transport := &recordingTransport{redirectPath: "/api/v1/clusters", status: http.StatusFound, location: "https://demo.example.test/api/v1/clusters"}
	client, err := New("https://hub.example.test", "")
	if err != nil {
		t.Fatal(err)
	}
	client.httpClient.Transport = transport
	if _, err := client.ListClusters(context.Background()); err != nil {
		t.Errorf("ListClusters() error = %v", err)
	}
}
