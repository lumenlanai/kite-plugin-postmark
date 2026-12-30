package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const sourceRoot = "https://plugins.lumenlan.com/v1/packages"

var (
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
)

type manifest struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Extensions struct {
		Kite struct {
			Protocol string `json:"protocol"`
		} `json:"com.lumenlan.kite"`
	} `json:"extensions"`
}

type artifact struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
}

type release struct {
	Name           string     `json:"name"`
	Version        string     `json:"version"`
	Protocol       string     `json:"protocol"`
	MinCore        string     `json:"minCore"`
	Source         string     `json:"source"`
	ManifestSHA256 string     `json:"manifestSha256"`
	Artifacts      []artifact `json:"artifacts"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	usage := errors.New("usage: release build -dist dist")
	if len(args) == 0 || args[0] != "build" {
		return usage
	}
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	dist := flags.String("dist", "dist", "directory with platform archives and release output")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *dist == "" {
		return usage
	}
	var tag *string
	if value, present := os.LookupEnv("RELEASE_TAG"); present {
		tag = &value
	}
	return build("plugin.json", *dist, tag)
}

func build(manifestPath, dist string, tag *string) error {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("decode plugin.json: %w", err)
	}
	if !namePattern.MatchString(m.Name) || !versionPattern.MatchString(m.Version) || m.Extensions.Kite.Protocol != "1.3" {
		return errors.New("plugin.json must declare a valid name, version, and Kite protocol 1.3")
	}
	if tag != nil && *tag != "v"+m.Version {
		return fmt.Errorf("release tag %q must equal %q", *tag, "v"+m.Version)
	}
	manifestSum := sha256.Sum256(raw)
	entry := release{
		Name: m.Name, Version: m.Version, Protocol: m.Extensions.Kite.Protocol,
		MinCore: "v0.53.0", Source: "official", ManifestSHA256: hex.EncodeToString(manifestSum[:]),
	}
	for _, platform := range []string{"any", "darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"} {
		filename := m.Name + "-" + m.Version + "-" + platform + ".zip"
		digest, err := fileSHA256(filepath.Join(dist, filename))
		if err != nil {
			return err
		}
		entry.Artifacts = append(entry.Artifacts, artifact{
			Platform: platform,
			URL:      sourceRoot + "/" + m.Name + "/" + m.Version + "/" + filename,
			SHA256:   digest,
		})
	}
	metadata, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dist, "plugin.json"), raw, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dist, "release.json"), append(metadata, '\n'), 0o644)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
