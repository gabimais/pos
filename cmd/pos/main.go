package main

import (
	"context"
	"embed"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gabimais/pos/internal/app"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", envOr("MERIDIAN_ADDR", ":8080"), "endereço HTTP")
	dbPath := flag.String("db", envOr("MERIDIAN_DB", "data/meridian.db"), "arquivo SQLite")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := os.MkdirAll(filepath.Dir(*dbPath), 0750); err != nil {
		logger.Error("não foi possível criar o diretório de dados", "error", err)
		os.Exit(1)
	}

	server, err := app.New(*dbPath, webFS)
	if err != nil {
		logger.Error("não foi possível iniciar a aplicação", "error", err)
		os.Exit(1)
	}

	httpServer := &http.Server{
		Addr:         *addr,
		Handler:      server,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			logger.Error("encerramento HTTP falhou", "error", err)
		}
	}()

	logger.Info("MERIDIAN POS iniciado", "addr", *addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("servidor HTTP encerrado inesperadamente", "error", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
