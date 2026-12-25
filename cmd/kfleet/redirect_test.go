package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestQuickstartPasswordStaysWithTheHubOnRedirect(t *testing.T) {
	leaked := make(chan string, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		leaked <- string(body)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(other.Close)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(hub.Close)
	address, err := url.Parse(hub.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}

	a := app{http: &http.Client{}, stdout: io.Discard, stderr: io.Discard}
	if err := a.connectAgents(context.Background(), port, "admin", "secret", 1); err == nil {
		t.Error("connectAgents() error = nil, want a refused redirect")
	}
	select {
	case body := <-leaked:
		t.Errorf("sent to the other address: %s", body)
	default:
	}
}
