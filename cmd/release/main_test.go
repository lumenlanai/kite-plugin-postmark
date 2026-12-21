package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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

func releaseFixture(t *testing.T) (string, string, map[string]any) {
	t.Helper()
	root := t.TempDir()
	dist := filepath.Join(root, "dist")
	if err := os.Mkdir(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, "plugin.json")
	manifestBytes := []byte("{\n  \"name\": \"postmark\", \"version\": \"1.0.0\",\n  \"extensions\": {\"com.lumenlan.kite\": {\"protocol\": \"1.0\"}}\n}\n")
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
		"name": "postmark", "version": "1.0.0", "protocol": "1.0", "source": "official", "minCore": "v0.51.0",
		"manifestSha256": fmt.Sprintf("%x", sha256.Sum256(manifestBytes)), "artifacts": artifacts,
	}
}
