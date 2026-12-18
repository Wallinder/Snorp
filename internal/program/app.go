package program

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"snorp/config"
	"snorp/internal/client"
	"snorp/internal/server"
	"snorp/internal/services/receiver"
	"snorp/internal/storage"
	"snorp/pkg/discord"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Application struct {
	StartTime time.Time
	Config    *config.Config
	Server    *http.Server
	Client    *http.Client
	PgPool    *pgxpool.Pool
	Discord   *discord.Discord
	Services  Services
	Storage   storage.Storage
}

type Services struct {
	Dispatcher *receiver.DispatcherService
}

func NewApplication(ctx context.Context) (*Application, error) {
	cfg, err := config.NewConfig()
	if err != nil {
		return nil, err
	}
	opts := cfg.Storage.FileStorage
	mode, err := opts.DirectoryMode()
	if err != nil {
		return nil, err
	}
	store, err := storage.NewStorage(opts.Path, mode)
	if err != nil {
		return nil, fmt.Errorf("initialize storage: %w", err)
	}
	httpClient := client.NewHttpClient()
	bot, err := discord.NewDiscordWithContext(ctx, httpClient, cfg.Bot.Identity, cfg.Bot.Api, cfg.Bot.ApiVersion)
	if err != nil {
		return nil, fmt.Errorf("initialize Discord: %w", err)
	}
	return &Application{
		Config:    cfg,
		Server:    server.NewHttpServer(),
		Client:    httpClient,
		StartTime: time.Now(),
		Discord:   bot,
		Storage:   store,
		Services:  Services{Dispatcher: receiver.NewDispatchService(bot, store)},
	}, nil
}

func (app *Application) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", app.Server.Addr)
	if err != nil {
		return fmt.Errorf("start HTTP server: %w", err)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	app.errorHandler(ctx, &wg)
	app.Services.Dispatcher.Start(ctx, &wg)
	wg.Go(func() {
		if err := app.Server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cancel(fmt.Errorf("HTTP server: %w", err))
		}
	})
	wg.Go(func() {
		if err := app.Discord.Run(ctx); err != nil {
			cancel(fmt.Errorf("Discord gateway: %w", err))
		}
	})

	<-ctx.Done()
	// The application context is already canceled. Give active HTTP requests
	// their own deadline to finish before returning.
	shutdownCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	err = app.Server.Shutdown(shutdownCtx)
	wg.Wait()
	if app.PgPool != nil {
		app.PgPool.Close()
	}
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		return errors.Join(cause, err)
	}
	return err
}
