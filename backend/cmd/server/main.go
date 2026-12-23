package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/rtsp-stream-viewer/backend/internal/config"
	"example.com/rtsp-stream-viewer/backend/internal/httpapi"
	"example.com/rtsp-stream-viewer/backend/internal/stream"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logLevel, err := config.ParseLogLevel(cfg.LogLevel)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))
	policy, err := stream.NewURLPolicyWithPaths(
		cfg.Environment,
		cfg.AllowedRTSPEndpoints,
		cfg.AllowedRTSPPaths,
	)
	if err != nil {
		return err
	}
	manager, err := stream.NewManager(context.Background(), stream.ManagerOptions{
		FFmpegPath:          cfg.FFmpegPath,
		MaxActiveStreams:    cfg.MaxActiveStreams,
		MaxViewersPerStream: cfg.MaxViewersPerStream,
		Policy:              policy,
		Logger:              logger,
	})
	if err != nil {
		return err
	}
	handler, err := httpapi.NewHandler(manager, cfg.HTTPAllowedOrigins, cfg.WebSocketAllowedOrigins, logger)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "address", cfg.HTTPAddr, "environment", cfg.Environment)
		serverErrors <- server.ListenAndServe()
	}()

	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	var serverErr error
	select {
	case serverErr = <-serverErrors:
		if !errors.Is(serverErr, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", serverErr)
		}
	case <-signalContext.Done():
		logger.Info("shutdown signal received")
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := manager.Close(shutdownContext); err != nil {
		logger.Error("stream manager shutdown incomplete", "error", err)
	}
	if err := server.Shutdown(shutdownContext); err != nil {
		logger.Error("HTTP server shutdown incomplete", "error", err)
		_ = server.Close()
	}

	if serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
		return serverErr
	}
	logger.Info("server shutdown complete")
	return nil
}
