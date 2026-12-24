package cmd

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeed(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.Copy(io.Discard, r.Body)
			return
		}
		io.CopyN(w, zeros{}, 25_000_000)
	}))
	defer server.Close()
	found := speedFindings(context.Background(), server.URL)
	if found[0].Status != good || !strings.Contains(found[0].Value, "Mbps down") {
		t.Errorf("got %+v", found[0])
	}
}

func TestSpeedTurnedAway(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	found := speedFindings(context.Background(), server.URL)
	if found[0].Status != unknown || !strings.Contains(found[0].Value, "too many") {
		t.Errorf("got %+v", found[0])
	}
}
