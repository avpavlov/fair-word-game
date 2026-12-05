package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/avpavlov/fair-word-game/internal/services"
)

// register handles POST /users: a new player gets an Ethereum account and an
// API key, which is shown only in this response.
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be JSON: {\"username\": \"...\"}")
		return
	}

	user, apiKey, err := s.users.Register(r.Context(), req.Username)
	switch {
	case errors.Is(err, services.ErrInvalidUsername):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrUsernameTaken):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		s.log.Error("register", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	default:
		s.log.Info("player registered", "username", user.Username, "address", user.Address)
		writeJSON(w, http.StatusCreated, map[string]string{
			"username": user.Username,
			"address":  user.Address.Hex(),
			"apiKey":   apiKey,
		})
	}
}
