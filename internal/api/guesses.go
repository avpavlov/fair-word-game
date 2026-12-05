package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/avpavlov/fair-word-game/internal/services"
)

// commitGuess handles POST /rounds/{roundId}/guesses (players only).
func (s *Server) commitGuess(w http.ResponseWriter, r *http.Request, player services.User) {
	roundID, err := strconv.ParseInt(r.PathValue("roundId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, services.ErrRoundNotFound.Error())
		return
	}
	var req struct {
		Word string `json:"word"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be JSON: {\"word\": \"...\"}")
		return
	}

	err = s.guesses.CommitGuess(r.Context(), player, roundID, req.Word)
	var rejected *services.RejectedError
	switch {
	case errors.Is(err, services.ErrInvalidWord):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrRoundNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrAlreadyGuessed):
		writeError(w, http.StatusConflict, err.Error())
	case errors.As(err, &rejected):
		writeError(w, http.StatusConflict, rejected.Reason)
	case errors.Is(err, services.ErrNotMined):
		s.log.Warn("commit guess", "err", err)
		writeError(w, http.StatusGatewayTimeout, services.ErrNotMined.Error())
	case err != nil:
		s.log.Error("commit guess", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		s.log.Info("guess committed", "round", roundID, "player", player.Username)
		w.WriteHeader(http.StatusNoContent)
	}
}
