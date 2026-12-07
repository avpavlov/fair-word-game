package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/avpavlov/fair-word-game/internal/services"
)

// medalJSON is a medal as the API shows it.
type medalJSON struct {
	TokenID int64  `json:"tokenId"`
	RoundID int64  `json:"roundId"`
	Rank    int    `json:"rank"`
	Winner  string `json:"winner"`
}

// listMedals handles GET /medals (players only): the caller's medals.
func (s *Server) listMedals(w http.ResponseWriter, r *http.Request, player services.User) {
	medals, err := s.medals.GetMedals(r.Context(), player)
	if err != nil {
		s.log.Error("list medals", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	body := make([]medalJSON, len(medals))
	for i, m := range medals {
		body[i] = medalJSON{TokenID: m.TokenID, RoundID: m.RoundID, Rank: m.Rank, Winner: m.Winner}
	}
	writeJSON(w, http.StatusOK, body)
}

// transferMedal handles POST /medals/{tokenId}/transfer (players only).
func (s *Server) transferMedal(w http.ResponseWriter, r *http.Request, holder services.User) {
	tokenID, err := strconv.ParseInt(r.PathValue("tokenId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, services.ErrMedalNotFound.Error())
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "request body must be JSON: {\"to\": \"...\"}")
		return
	}
	err = s.medals.TransferMedal(r.Context(), holder, tokenID, req.To)
	if err == nil {
		s.log.Info("medal transferred", "medal", tokenID, "from", holder.Username, "to", req.To)
	}
	s.writeMedalResult(w, "transfer medal", err)
}

// burnMedal handles POST /medals/{tokenId}/burn (players only).
func (s *Server) burnMedal(w http.ResponseWriter, r *http.Request, holder services.User) {
	tokenID, err := strconv.ParseInt(r.PathValue("tokenId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, services.ErrMedalNotFound.Error())
		return
	}
	err = s.medals.BurnMedal(r.Context(), holder, tokenID)
	if err == nil {
		s.log.Info("medal burned", "medal", tokenID, "by", holder.Username)
	}
	s.writeMedalResult(w, "burn medal", err)
}

// writeMedalResult answers a transfer or burn: 204, or the error's status.
func (s *Server) writeMedalResult(w http.ResponseWriter, action string, err error) {
	var rejected *services.RejectedError
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, services.ErrInvalidUsername), errors.Is(err, services.ErrAlreadyHolder):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrNotHolder):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, services.ErrMedalNotFound), errors.Is(err, services.ErrPlayerNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrMedalBusy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.As(err, &rejected):
		writeError(w, http.StatusConflict, rejected.Reason)
	case errors.Is(err, services.ErrNotMined):
		s.log.Warn(action, "err", err)
		writeError(w, http.StatusGatewayTimeout, services.ErrNotMined.Error())
	default:
		s.log.Error(action, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
