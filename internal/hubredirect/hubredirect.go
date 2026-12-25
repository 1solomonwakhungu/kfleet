// Package hubredirect keeps hub credentials from following a redirect to
// another address.
package hubredirect

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const maxRedirects = 10

// Check is an http.Client CheckRedirect function for requests that carry a
// password, a session, or a token. The standard client repeats the body on 307
// and 308, and keeps cookies and the Authorization header when only the port or
// the scheme changes.
//
// Check follows redirects within one origin, and from http on port 80 to https
// on port 443 of the same host, which is how an ingress enforces HTTPS.
func Check(request *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after 10 redirects")
	}
	from, to := via[len(via)-1].URL, request.URL
	if sameHost(from, to) {
		if from.Scheme == to.Scheme && port(from) == port(to) {
			return nil
		}
		if from.Scheme == "http" && port(from) == "80" && to.Scheme == "https" && port(to) == "443" {
			return nil
		}
	}
	target := to.Scheme + "://" + to.Host
	if from.Scheme == "https" && to.Scheme != "https" {
		return fmt.Errorf("the hub redirects from HTTPS to %s, and credentials are not sent on without encryption; check the hub's ingress or proxy", target)
	}
	return fmt.Errorf("the hub redirects to %s, and credentials are not sent on to another address; if that is your hub, set KFLEET_HUB_URL to it", target)
}

func sameHost(a, b *url.URL) bool {
	return strings.EqualFold(a.Hostname(), b.Hostname())
}

func port(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}
