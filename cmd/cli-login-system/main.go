package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"cli-login-system/internal/cli"
	"cli-login-system/internal/config"
	"cli-login-system/internal/service"
	"cli-login-system/internal/store"
)

func main() {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	_ = signalCtx

	ctx := context.Background()

	cfg := config.Load()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	if err := store.Migrate(ctx, db); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	authService := service.NewAuthService(db, cfg)
	app := cli.NewApp(authService, cfg)

	if err := app.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
