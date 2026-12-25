package version

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// releasePleaseVersion matches what release-please's generic updater rewrites
// on a marked line. It also matches part of an IP address such as 127.0.0.1.
var releasePleaseVersion = regexp.MustCompile(`\d+\.\d+\.\d+`)

// Release PRs replace every version-shaped string next to an x-release-please
// marker, so anything there that is not the current version gets corrupted.
func TestReleaseMarkersCoverOnlyTheCurrentVersion(t *testing.T) {
	root := filepath.Join("..", "..")

	var manifest map[string]string
	readJSON(t, filepath.Join(root, ".release-please-manifest.json"), &manifest)
	current := manifest["."]
	if current == "" {
		t.Fatal("no version recorded in .release-please-manifest.json")
	}

	var config struct {
		Packages map[string]struct {
			ExtraFiles []struct {
				Path string `json:"path"`
			} `json:"extra-files"`
		} `json:"packages"`
	}
	readJSON(t, filepath.Join(root, "release-please-config.json"), &config)
	files := config.Packages["."].ExtraFiles
	if len(files) == 0 {
		t.Fatal("no extra-files recorded in release-please-config.json")
	}

	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		if err != nil {
			t.Fatal(err)
		}
		inBlock, matches := false, 0
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "x-release-please-start-version") {
				inBlock = true
				continue
			}
			if strings.Contains(line, "x-release-please-end") {
				inBlock = false
				continue
			}
			if !inBlock && !strings.Contains(line, "x-release-please-version") {
				continue
			}
			for _, found := range releasePleaseVersion.FindAllString(line, -1) {
				matches++
				if found != current {
					t.Errorf("%s:%d: the next release would rewrite %q, which is not the current version %s", file.Path, i+1, found, current)
				}
			}
		}
		if matches == 0 {
			t.Errorf("%s: no version found next to an x-release-please marker", file.Path)
		}
	}
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
