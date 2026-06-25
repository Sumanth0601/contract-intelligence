package contracts

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type parseRequest struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

func (h *Handler) ParseContract(w http.ResponseWriter, r *http.Request) {
	var req parseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", "INVALID_REQUEST")
		return
	}
	if req.Name == "" || req.Text == "" {
		writeError(w, http.StatusBadRequest, "name and text are required", "MISSING_FIELDS")
		return
	}

	result, err := h.svc.ParseContract(r.Context(), req.Name, req.Text)
	if err != nil {
		var parseErr *LLMParseError
		if errors.As(err, &parseErr) {
			writeError(w, http.StatusUnprocessableEntity, "LLM returned unparseable output", "LLM_PARSE_ERROR")
			return
		}
		log.Printf("ERROR ParseContract: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error", "INTERNAL_ERROR")
		return
	}

	writeJSON(w, http.StatusCreated, result)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}
