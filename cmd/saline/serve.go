package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"saline/internal/api"
	"saline/internal/embed"
	"saline/internal/store"
)

// serve runs the HTTP API until it is interrupted.
func serve(address string) error {
	if address == "" {
		address = "127.0.0.1:8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	server := &http.Server{
		Handler:           (&api.Server{Store: db, Log: log, Embed: embed.Default().Query}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Info("listening", "address", listener.Addr().String())
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	go func() {
		start := time.Now()
		if err := db.Warm(ctx); err != nil {
			log.Warn("searches may be slow at first", "error", err)
			return
		}
		log.Info("database is in memory", "took", time.Since(start).Round(time.Millisecond))
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	// Let requests in progress finish.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(ctx)
}

// serveMCP talks to one local agent. Only protocol messages may go to standard
// output.
func serveMCP() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	err = (&api.Server{Store: db, Log: log, Embed: embed.Default().Query}).MCP().Run(ctx, &mcp.StdioTransport{})
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
