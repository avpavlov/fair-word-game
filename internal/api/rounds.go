package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/avpavlov/fair-word-game/internal/services"
)

// roundJSON is a round as the API shows it: no solution, no chain details.
type roundJSON struct {
	ID       int64     `json:"id"`
	Deadline time.Time `json:"deadline"`
}

func toRoundJSON(r services.Round) roundJSON {
	return roundJSON{ID: r.ID, Deadline: r.Deadline.UTC()}
}

// startRound handles POST /rounds (gamemaster only).
func (s *Server) startRound(w http.ResponseWriter, r *http.Request, gamemaster services.User) {
	var req struct {
		Solution string `json:"solution"`
		Seconds  int    `json:"seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be JSON: {\"solution\": \"...\", \"seconds\": ...}")
		return
	}

	round, err := s.rounds.StartRound(r.Context(), gamemaster, req.Solution, req.Seconds)
	switch {
	case errors.Is(err, services.ErrInvalidWord), errors.Is(err, services.ErrInvalidSeconds):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotMined):
		s.log.Warn("start round", "err", err)
		writeError(w, http.StatusGatewayTimeout, services.ErrNotMined.Error())
	case err != nil:
		s.log.Error("start round", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		s.log.Info("round started", "round", round.ID, "deadline", round.Deadline)
		writeJSON(w, http.StatusCreated, toRoundJSON(round))
	}
}

// listOpenRounds handles GET /rounds.
func (s *Server) listOpenRounds(w http.ResponseWriter, r *http.Request) {
	open, err := s.rounds.GetOpenRounds(r.Context())
	if err != nil {
		s.log.Error("list open rounds", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	body := make([]roundJSON, len(open))
	for i, round := range open {
		body[i] = toRoundJSON(round)
	}
	writeJSON(w, http.StatusOK, body)
}

// getRound handles GET /rounds/{roundId}.
func (s *Server) getRound(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("roundId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, services.ErrRoundNotFound.Error())
		return
	}
	round, err := s.rounds.GetRound(r.Context(), id)
	switch {
	case errors.Is(err, services.ErrRoundNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.log.Error("get round", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		writeJSON(w, http.StatusOK, toRoundJSON(round))
	}
}
