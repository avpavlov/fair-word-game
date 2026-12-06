package api

import (
	"net/http"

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
