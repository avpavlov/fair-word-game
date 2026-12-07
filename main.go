// Fair Word Game API service.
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

	"github.com/avpavlov/fair-word-game/internal/api"
	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/services"
	"github.com/avpavlov/fair-word-game/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("service stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Stop on Ctrl+C or when Docker sends SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	// Database initialization: schema, then the single gamemaster.
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	keystore, err := keystore.New(cfg.MasterKey)
	if err != nil {
		return err
	}
	userService := services.NewUserService(st, keystore)
	gamemaster, err := userService.GetOrCreateGamemaster(ctx, cfg.GamemasterAPIKey)
	if err != nil {
		return err
	}
	log.Info("gamemaster ready", "address", gamemaster.Address.Hex())

	// The contracts: deployed by the service account on first start, and again
	// after the chain is wiped.
	chain, err := blockchain.New(ctx, st, cfg.BesuEndpoint, cfg.TxTimeout)
	if err != nil {
		return err
	}
	defer chain.Close()
	deploymentService := services.NewDeploymentService(st, chain, keystore)
	serviceKey, err := deploymentService.GetOrCreateServiceKey(ctx)
	if err != nil {
		return err
	}
	dep, err := deploymentService.GetOrCreateDeployment(ctx, serviceKey,
		cfg.PublicURL+"/metadata/", uint64(cfg.RevealWindow.Seconds()))
	if err != nil {
		return err
	}
	log.Info("contracts deployed", "deployment", dep.ID, "wordGame", dep.WordGame.Hex(), "medals", dep.Medals.Hex())

	roundService := services.NewRoundService(st, keystore, userService, chain, serviceKey, dep.ID, dep.WordGame, cfg.RevealWindow)
	guessService := services.NewGuessService(st, keystore, userService, roundService, chain, dep.WordGame)
	medalService := services.NewMedalService(st, userService, chain, dep.ID, dep.Medals)
	go reconcile(ctx, cfg.TxTimeout, log, roundService.Reconcile, guessService.Reconcile, medalService.Reconcile)
	revealService := services.NewRevealService(st, keystore, userService, chain, dep.ID, dep.WordGame, cfg.RevealWindow)
	go revealAndFinalize(ctx, log, revealService, roundService)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewServer(healthCheck(st, chain, dep, log), userService, roundService, guessService, medalService, log).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx) // let requests in flight finish
	}()

	log.Info("listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// healthCheck reports whether Postgres and the chain can be reached, and which
// deployment of the contracts is in use.
func healthCheck(st *store.Store, chain *blockchain.Blockchain, dep services.Deployment, log *slog.Logger) api.HealthCheck {
	return func(ctx context.Context) (map[string]any, error) {
		if err := st.Ping(ctx); err != nil {
			log.Warn("health: database unreachable", "err", err)
			return nil, errors.New("database unreachable")
		}
		chainID, err := chain.ChainID(ctx)
		if err != nil {
			log.Warn("health: chain unreachable", "err", err)
			return nil, errors.New("chain unreachable")
		}
		return map[string]any{
			"status":     "ok",
			"chainId":    chainID,
			"deployment": dep.ID,
			"wordGame":   dep.WordGame.Hex(),
		}, nil
	}
}

// reconcile runs each reconciler every 10 seconds until ctx ends. A row is
// looked at once its request must be over: after twice the time a request waits
// for its transaction.
func reconcile(ctx context.Context, txTimeout time.Duration, log *slog.Logger,
	reconcilers ...func(ctx context.Context, olderThan time.Duration, log *slog.Logger) error) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, reconcile := range reconcilers {
				if err := reconcile(ctx, 2*txTimeout, log); err != nil {
					log.Warn("reconcile", "err", err)
				}
			}
		}
	}
}

// revealAndFinalize runs, every 2 seconds (a block) until ctx ends, a reveal pass
// and then a finalize pass. The wait starts after a pass ends, so passes never
// overlap.
func revealAndFinalize(ctx context.Context, log *slog.Logger, revealService *services.RevealService, roundService *services.RoundService) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		if err := revealService.Reveal(ctx, log); err != nil {
			log.Warn("reveal", "err", err)
		}
		if err := roundService.Finalize(ctx, log); err != nil {
			log.Warn("finalize", "err", err)
		}
	}
}
