package sdr

import (
	"encoding/json"
	"errors"
	"net/http"
)

type Handler struct {
	Arb *Arbiter
}

func NewHandler(arb *Arbiter) *Handler {
	return &Handler{Arb: arb}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/sdr/status":
		writeJSON(w, http.StatusOK, h.Arb.Status(r.Context()))
	case r.Method == http.MethodPost && r.URL.Path == "/api/sdr/stop":
		h.Arb.Stop()
		writeJSON(w, http.StatusOK, h.Arb.Status(r.Context()))
	case r.Method == http.MethodPost && r.URL.Path == "/api/sdr/start":
		var body struct {
			Mode    Mode  `json:"mode"`
			StartHz int64 `json:"start_hz"`
			EndHz   int64 `json:"end_hz"`
			BinHz   int64 `json:"bin_hz"`
			Gain    int   `json:"gain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		err := h.Arb.Start(r.Context(), body.Mode, SpectrumRequest{
			StartHz: body.StartHz,
			EndHz:   body.EndHz,
			BinHz:   body.BinHz,
			Gain:    body.Gain,
		})
		if err != nil {
			code := http.StatusBadRequest
			if errors.Is(err, ErrBusy) {
				code = http.StatusConflict
			}
			writeJSON(w, code, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, h.Arb.Status(r.Context()))
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
