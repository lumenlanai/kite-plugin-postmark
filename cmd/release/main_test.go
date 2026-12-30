package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildRelease(t *testing.T) {
	manifestPath, dist, expected := releaseFixture(t)
	matchingTag := "v1.0.0"
	for _, tag := range []*string{nil, &matchingTag} {
		if err := build(manifestPath, dist, tag); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(dist, "release.json"))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(body, &fields); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(fields, expected) {
			t.Fatalf("unexpected release metadata: %s", body)
		}
		original, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(filepath.Join(dist, "plugin.json"))
		if err != nil || !bytes.Equal(copied, original) {
			t.Fatalf("plugin.json attachment differs from the original: %v", err)
		}
	}
}

func TestBuildRejectsMismatchedTag(t *testing.T) {
	manifestPath, dist, _ := releaseFixture(t)
	for _, tag := range []string{"v1.0.1", ""} {
		if err := build(manifestPath, dist, &tag); err == nil || !strings.Contains(err.Error(), `must equal "v1.0.0"`) {
			t.Fatalf("unexpected error for release tag %q: %v", tag, err)
		}
		for _, filename := range []string{"release.json", "plugin.json"} {
			if _, err := os.Stat(filepath.Join(dist, filename)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected attachment %s after rejecting release tag %q: %v", filename, tag, err)
			}
		}
	}
}

func TestBuildRejectsUnsupportedProtocol(t *testing.T) {
	for _, protocol := range []string{"", "1.2", "1.4", "2.0"} {
		t.Run("protocol "+protocol, func(t *testing.T) {
			manifestPath, dist, _ := releaseFixture(t)
			raw, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.ReplaceAll(raw, []byte(`"protocol": "1.3"`), []byte(`"protocol": "`+protocol+`"`))
			if err := os.WriteFile(manifestPath, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := build(manifestPath, dist, nil); err == nil {
				t.Fatalf("build accepted Kite protocol %q", protocol)
			}
		})
	}
}

func TestPackagesCarryTheGuide(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	rawManifest, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		t.Fatal(err)
	}
	platforms := []string{"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"}
	wantModified := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	frontmatter := []byte("---\nname: postmark\ndescription: Manage Postmark sending domains and verify DKIM and return-path records through the Postmark plugin.\n---\n")

	packageOnce := func(tz string) map[string][]byte {
		t.Helper()
		dir := t.TempDir()
		cmd := exec.Command("make", "package", "GO=true", "CURDIR="+dir)
		cmd.Dir = root
		cmd.Env = withEnv(os.Environ(), "TZ", tz)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("make package (TZ=%s): %v\n%s", tz, err, output)
		}
		archives := make(map[string][]byte, len(platforms))
		for _, platform := range platforms {
			filename := m.Name + "-" + m.Version + "-" + platform + ".zip"
			archives[platform], err = os.ReadFile(filepath.Join(dir, "dist", filename))
			if err != nil {
				t.Fatal(err)
			}
		}
		return archives
	}

	first := packageOnce("UTC")
	time.Sleep(2100 * time.Millisecond)
	second := packageOnce("Asia/Shanghai")
	for _, platform := range platforms {
		if !bytes.Equal(first[platform], second[platform]) {
			t.Errorf("%s archive differs between TZ=UTC and TZ=Asia/Shanghai", platform)
		}
		data := first[platform]
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("%s: %v", platform, err)
		}
		found := false
		for _, f := range reader.File {
			if strings.HasPrefix(f.Name, "./") || strings.HasPrefix(f.Name, "/") {
				t.Errorf("%s: entry %q has a path prefix", platform, f.Name)
			}
			if !f.Modified.Equal(wantModified) {
				t.Errorf("%s: entry %q modified = %s, want 2020-01-01T00:00:00Z", platform, f.Name, f.Modified.UTC().Format(time.RFC3339))
			}
			if f.Name != "skills/postmark/SKILL.md" {
				continue
			}
			found = true
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if len(body) == 0 || !bytes.HasPrefix(body, frontmatter) || len(bytes.TrimSpace(body[len(frontmatter):])) == 0 {
				t.Errorf("%s: skills/postmark/SKILL.md is empty or has wrong frontmatter", platform)
			}
		}
		if !found {
			t.Errorf("%s: missing skills/postmark/SKILL.md", platform)
		}
	}
}

func withEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if !strings.HasPrefix(item, prefix) {
			out = append(out, item)
		}
	}
	return append(out, prefix+value)
}

func releaseFixture(t *testing.T) (string, string, map[string]any) {
	t.Helper()
	root := t.TempDir()
	dist := filepath.Join(root, "dist")
	if err := os.Mkdir(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, "plugin.json")
	manifestBytes := []byte("{\n  \"name\": \"postmark\", \"version\": \"1.0.0\",\n  \"extensions\": {\"com.lumenlan.kite\": {\"protocol\": \"1.3\"}}\n}\n")
	if err := os.WriteFile(manifestPath, manifestBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	var artifacts []any
	for _, platform := range []string{"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"} {
		filename := "postmark-1.0.0-" + platform + ".zip"
		content := []byte("fixture for " + platform)
		if err := os.WriteFile(filepath.Join(dist, filename), content, 0o644); err != nil {
			t.Fatal(err)
		}
		artifacts = append(artifacts, map[string]any{
			"platform": platform,
			"url":      "https://plugins.lumenlan.com/v1/packages/postmark/1.0.0/" + filename,
			"sha256":   fmt.Sprintf("%x", sha256.Sum256(content)),
		})
	}
	return manifestPath, dist, map[string]any{
		"name": "postmark", "version": "1.0.0", "protocol": "1.3", "source": "official", "minCore": "v0.53.0",
		"manifestSha256": fmt.Sprintf("%x", sha256.Sum256(manifestBytes)), "artifacts": artifacts,
	}
}
