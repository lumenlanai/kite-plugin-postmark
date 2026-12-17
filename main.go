package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/lumenlanai/kite-plugin-postmark/internal/postmark"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := serve(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(ctx context.Context) error {
	plugin, err := postmark.NewServer("postmark", "1.0.0")
	if err != nil {
		return err
	}
	return plugin.ServeStdio(ctx, os.Stdin, os.Stdout)
}
