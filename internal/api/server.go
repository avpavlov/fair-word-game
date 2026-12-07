// Package api serves the HTTP API.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/avpavlov/fair-word-game/internal/services"
)

// HealthCheck checks what the service depends on and returns what /health
// shows, or an error saying what is unreachable.
type HealthCheck func(ctx context.Context) (map[string]any, error)

type Server struct {
	check   HealthCheck
	users   *services.UserService
	rounds  *services.RoundService
	guesses *services.GuessService
	medals  *services.MedalService
	log     *slog.Logger
}

func NewServer(check HealthCheck, users *services.UserService, rounds *services.RoundService,
	guesses *services.GuessService, medals *services.MedalService, log *slog.Logger) *Server {
	return &Server{check: check, users: users, rounds: rounds, guesses: guesses, medals: medals, log: log}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /users", s.register)
	mux.HandleFunc("POST /rounds", s.authenticate(services.RoleGamemaster, s.startRound))
	mux.HandleFunc("GET /rounds", s.listOpenRounds)
	mux.HandleFunc("GET /rounds/{roundId}", s.getRound)
	mux.HandleFunc("POST /rounds/{roundId}/guesses", s.authenticate(services.RolePlayer, s.commitGuess))
	mux.HandleFunc("GET /medals", s.authenticate(services.RolePlayer, s.listMedals))
	mux.HandleFunc("POST /medals/{tokenId}/transfer", s.authenticate(services.RolePlayer, s.transferMedal))
	mux.HandleFunc("POST /medals/{tokenId}/burn", s.authenticate(services.RolePlayer, s.burnMedal))
	return mux
}

// authenticate lets only users with the given role call next. It finds the
// caller by the X-Api-Key header and answers 401 (unknown key) or 403 (wrong
// role) itself; next runs only for a caller with the role, and gets them as user.
func (s *Server) authenticate(role string, next func(w http.ResponseWriter, r *http.Request, user services.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := s.users.Authenticate(r.Context(), r.Header.Get("X-Api-Key"))
		switch {
		case errors.Is(err, services.ErrUnauthorized):
			writeError(w, http.StatusUnauthorized, err.Error())
		case err != nil:
			s.log.Error("authenticate", "err", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		case user.Role != role:
			writeError(w, http.StatusForbidden, "only a "+role+" can do this")
		default:
			next(w, r, user)
		}
	}
}

// health answers 200 with what the health check returns, or 503. It is for
// operators, Docker and load balancers, so it is not part of the OpenAPI
// definition.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	status, err := s.check(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}
