// Command server runs the unified local-state service: it serves the web
// frontend and the JSON APIs for workspaces, the local simulator and the
// versioned empty-state action guide.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"uid5-0055/internal/api"
	"uid5-0055/internal/domain"
	"uid5-0055/internal/guide"
	"uid5-0055/internal/simulator"
	"uid5-0055/web"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:18080"), "HTTP listen address")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	workspaceIDs := make([]string, 0, len(domain.Workspaces()))
	for _, ws := range domain.Workspaces() {
		workspaceIDs = append(workspaceIDs, ws.ID)
	}

	sim := simulator.New(workspaceIDs)
	guideStore := guide.NewStore(workspaceIDs)
	dataStore := api.NewDataStore()
	server := api.New(sim, guideStore, dataStore, web.FS)

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Warn("configured address unavailable; falling back to a random free port", "addr", *addr, "error", err)
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			logger.Error("cannot listen on any address", "error", err)
			os.Exit(1)
		}
	}
	actualAddr := listener.Addr().String()

	httpServer := &http.Server{
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("local unified-state service listening", "addr", actualAddr, "workspaces", workspaceIDs)
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("server stopped")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
