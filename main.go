package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"

	"github.com/lumenlanai/kite-plugin-postmark/internal/postmark"
)

//go:embed plugin.json
var manifestJSON []byte

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := serve(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(ctx context.Context) error {
	var manifest struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		return err
	}
	plugin, err := postmark.NewServer(manifest.Name, manifest.Version)
	if err != nil {
		return err
	}
	return plugin.ServeStdio(ctx, os.Stdin, os.Stdout)
}
