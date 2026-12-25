package cmd

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
)

const releasesURL = "https://github.com/SEF-101/sef/releases"

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "update",
		Short: "Update sef to the newest version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if version == "dev" {
				return errors.New("this copy was built from source; update it with git pull and go build")
			}
			client := &http.Client{Timeout: 2 * time.Minute}
			latest, err := latestTag(client, releasesURL)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if semver.Compare(latest, "v"+version) <= 0 {
				fmt.Fprintf(out, "Already up to date (%s).\n", version)
				return nil
			}
			binary, err := download(client, releasesURL+"/download/"+latest, assetName(), "Downloading "+strings.TrimPrefix(latest, "v"))
			if err != nil {
				return err
			}
			target, err := os.Executable()
			if err != nil {
				return err
			}
			if target, err = filepath.EvalSymlinks(target); err != nil {
				return err
			}
			if err := replace(target, binary); err != nil {
				return err
			}
			fmt.Fprintf(out, "Updated %s → %s.\n", version, strings.TrimPrefix(latest, "v"))
			return nil
		},
	})
}

// assetName must match the names in .goreleaser.yaml.
func assetName() string {
	name := "sef_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// latestTag reads the version from where /releases/latest redirects, which,
// unlike the GitHub API, has no hourly limit for signed-out use.
func latestTag(client *http.Client, releases string) (string, error) {
	noFollow := *client
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := noFollow.Get(releases + "/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	tag := path.Base(resp.Header.Get("Location"))
	if !semver.IsValid(tag) {
		return "", fmt.Errorf("could not find the newest release at %s", releases)
	}
	return tag, nil
}

// download fetches a release file and checks it against checksums.txt. The label
// goes next to the loading bar.
func download(client *http.Client, base, name, label string) ([]byte, error) {
	sums, err := get(client, base+"/checksums.txt", "")
	if err != nil {
		return nil, err
	}
	var want string
	lines := bufio.NewScanner(bytes.NewReader(sums))
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) == 2 && fields[1] == name {
			want = fields[0]
		}
	}
	if want == "" {
		return nil, fmt.Errorf("this release has no %s", name)
	}
	data, err := get(client, base+"/"+name, label)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("%s does not match its checksum; nothing was changed", name)
	}
	return data, nil
}

// get fetches a file, with a loading bar if there is a label.
func get(client *http.Client, url, label string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	if label == "" {
		return io.ReadAll(resp.Body)
	}
	bar := ui.NewProgress(os.Stdout, label, resp.ContentLength)
	defer bar.Close()
	return io.ReadAll(io.TeeReader(resp.Body, bar))
}

// replace swaps the program at target for a new one, putting the old one back on failure.
func replace(target string, binary []byte) error {
	next, old := target+".new", target+".old"
	if err := os.WriteFile(next, binary, 0o755); err != nil {
		return err
	}
	defer os.Remove(next)
	// Windows cannot overwrite a running program but can rename it. The leftover
	// .old file there is removed by the next update.
	os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		return err
	}
	if err := os.Rename(next, target); err != nil {
		return errors.Join(err, os.Rename(old, target))
	}
	os.Remove(old)
	return nil
}
