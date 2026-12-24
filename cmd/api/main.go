package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Ethan-y-free/shop-go/internal/app"
	"github.com/Ethan-y-free/shop-go/pkg/config"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
)

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config load: %w", err)
	}

	logger.Init(cfg.Env)

	application, err := app.New(cfg)
	if err != nil {
		return fmt.Errorf("app new: %w", err)
	}
	defer application.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := application.Run(ctx); err != nil {
		return fmt.Errorf("app run: %w", err)
	}

	logger.Info("server stopped gracefully")
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
