package cmd

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCleanTranscript(t *testing.T) {
	if got := cleanTranscript(" Hello there.\n [BLANK_AUDIO]\n\n (music)\n It was [redacted] by them.\n"); got != "Hello there.\nIt was [redacted] by them.\n" {
		t.Errorf("got %q", got)
	}
	if got := cleanTranscript(" [BLANK_AUDIO]\n"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestFollowProgress(t *testing.T) {
	var out strings.Builder
	said := followProgress(strings.NewReader("whisper_print_progress_callback: progress =  50%\n"+strings.Repeat("x", 2<<20)), &out)
	if said != "" || out.Len() != 0 {
		t.Errorf("said %d, printed %q", len(said), out.String())
	}
	if got := followProgress(strings.NewReader("one\nerror: no model\n"), &out); !strings.Contains(got, "no model") {
		t.Errorf("got %q", got)
	}
}

func TestDownloadFileChecks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("hello")) }))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "file")
	file := speechFile{"file", server.URL, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", 5}
	if err := downloadFile(t.Context(), file, path, "x"); err != nil {
		t.Fatal(err)
	}
	os.Remove(path)
	file.sha256 = strings.Repeat("0", 64)
	if err := downloadFile(t.Context(), file, path, "x"); err == nil {
		t.Error("kept a file that was changed on the way")
	}
	if left, _ := os.ReadDir(filepath.Dir(path)); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestUnpackSpeechStaysInside(t *testing.T) {
	dir := t.TempDir()
	outside := []string{"../../evil.dll", `..\..\evil2.dll`, "Release/whisper-cli.exe", "Release/readme.txt"}
	zipped := filepath.Join(dir, "a.zip")
	file, err := os.Create(zipped)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	for _, name := range outside {
		w, _ := z.Create(name)
		w.Write([]byte("x"))
	}
	z.Close()
	file.Close()
	packed := filepath.Join(dir, "a.tar.gz")
	if file, err = os.Create(packed); err != nil {
		t.Fatal(err)
	}
	g := gzip.NewWriter(file)
	tarred := tar.NewWriter(g)
	tarred.WriteHeader(&tar.Header{Name: "x/whisper-cli", Typeflag: tar.TypeReg, Size: 1, Mode: 0o755})
	tarred.Write([]byte("x"))
	tarred.WriteHeader(&tar.Header{Name: "../libx.so", Typeflag: tar.TypeSymlink, Linkname: "../../libx.so.1"})
	tarred.Close()
	g.Close()
	file.Close()
	for archive, want := range map[string]int{zipped: 3, packed: 2} {
		if archive == packed && runtime.GOOS == "windows" {
			continue // links need extra rights there, and it only gets zip files
		}
		into := filepath.Join(dir, "deep", "er", filepath.Base(archive)+".d")
		if err := os.MkdirAll(into, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := unpackSpeech(archive, into); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadDir(into); len(got) != want {
			t.Errorf("%s: got %v", archive, got)
		}
	}
	if around, _ := os.ReadDir(filepath.Join(dir, "deep")); len(around) != 1 {
		t.Errorf("wrote outside: %v", around)
	}
}
