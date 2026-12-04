// Package api serves the HTTP API.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	db  *pgxpool.Pool
	eth *ethclient.Client
	log *slog.Logger
}

func NewServer(db *pgxpool.Pool, eth *ethclient.Client, log *slog.Logger) *Server {
	return &Server{db: db, eth: eth, log: log}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	return mux
}

// health reports whether Postgres and the chain can be reached. It is for
// Docker and load balancers, so it is not part of the OpenAPI definition.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.Ping(ctx); err != nil {
		s.log.Warn("health: database unreachable", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database unreachable"})
		return
	}
	chainID, err := s.eth.ChainID(ctx)
	if err != nil {
		s.log.Warn("health: chain unreachable", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "chain unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "chainId": chainID})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
