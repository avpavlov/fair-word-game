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

	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/avpavlov/fair-word-game/internal/api"
	"github.com/avpavlov/fair-word-game/internal/chain"
	"github.com/avpavlov/fair-word-game/internal/config"
	"github.com/avpavlov/fair-word-game/internal/deploy"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
	"github.com/avpavlov/fair-word-game/internal/users"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("service stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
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
	ks, err := keystore.New(cfg.MasterKey)
	if err != nil {
		return err
	}
	userService := users.NewService(st, ks)
	gamemaster, err := userService.GetOrCreateGamemaster(ctx, cfg.GamemasterAPIKey)
	if err != nil {
		return err
	}
	log.Info("gamemaster ready", "address", gamemaster.Address.Hex())

	eth, err := ethclient.DialContext(ctx, cfg.BesuEndpoint)
	if err != nil {
		return err
	}
	defer eth.Close()

	// The contracts: deployed by the service account on first start, and again
	// after the chain is wiped.
	sender, err := chain.NewSender(ctx, st, eth, cfg.TxTimeout)
	if err != nil {
		return err
	}
	serviceKey, err := deploy.GetOrCreateServiceKey(ctx, st, ks)
	if err != nil {
		return err
	}
	dep, err := deploy.GetOrCreateDeployment(ctx, st, eth, sender, serviceKey,
		cfg.PublicURL+"/metadata/", uint64(cfg.RevealWindow.Seconds()))
	if err != nil {
		return err
	}
	log.Info("contracts deployed", "deployment", dep.ID, "wordGame", dep.WordGame.Hex())

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewServer(st, eth, dep, userService, log).Routes(),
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
