package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"snorp/internal/program"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	app, err := program.NewApplication(ctx)
	if err == nil {
		err = app.Run(ctx)
	}
	stop()
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("snorp stopped", "error", err)
		os.Exit(1)
	}
	slog.Info("snorp stopped gracefully")
}
