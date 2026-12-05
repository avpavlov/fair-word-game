// Package api serves the HTTP API.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/services"
	"github.com/avpavlov/fair-word-game/internal/store"
)

type Server struct {
	store      *store.Store
	blockchain *blockchain.Blockchain
	dep        services.Deployment
	users      *services.UserService
	log        *slog.Logger
}

func NewServer(st *store.Store, blockchain *blockchain.Blockchain, dep services.Deployment, users *services.UserService, log *slog.Logger) *Server {
	return &Server{store: st, blockchain: blockchain, dep: dep, users: users, log: log}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /users", s.register)
	return mux
}

// health reports whether Postgres and the chain can be reached, and which
// deployment of the contracts is in use. It is for operators, Docker and load
// balancers, so it is not part of the OpenAPI definition.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		s.log.Warn("health: database unreachable", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database unreachable")
		return
	}
	chainID, err := s.blockchain.ChainID(ctx)
	if err != nil {
		s.log.Warn("health: chain unreachable", "err", err)
		writeError(w, http.StatusServiceUnavailable, "chain unreachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"chainId":    chainID,
		"deployment": s.dep.ID,
		"wordGame":   s.dep.WordGame.Hex(),
	})
}
