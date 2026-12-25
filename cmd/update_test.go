package cmd

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLatestTagAndDownload(t *testing.T) {
	good := []byte("new program")
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tag/v1.2.3", http.StatusFound)
	})
	mux.HandleFunc("/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%x  good\n%x  tampered\n", sha256.Sum256(good), sha256.Sum256(good))
	})
	mux.HandleFunc("/good", func(w http.ResponseWriter, r *http.Request) { w.Write(good) })
	mux.HandleFunc("/tampered", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("evil")) })
	server := httptest.NewServer(mux)
	defer server.Close()

	if tag, err := latestTag(server.Client(), server.URL); err != nil || tag != "v1.2.3" {
		t.Fatalf("latestTag = %q, %v", tag, err)
	}
	if data, err := download(server.Client(), server.URL, "good", "Downloading"); err != nil || string(data) != string(good) {
		t.Fatalf("download good = %q, %v", data, err)
	}
	for _, name := range []string{"tampered", "missing"} {
		if _, err := download(server.Client(), server.URL, name, "Downloading"); err == nil {
			t.Errorf("download %s should fail", name)
		}
	}
}

func TestReplace(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sef")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replace(target, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "new" {
		t.Fatalf("got %q", data)
	}
}
