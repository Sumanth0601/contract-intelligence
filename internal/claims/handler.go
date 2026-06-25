package claims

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

type validateRequest struct {
	ContractID string       `json:"contract_id"`
	Claims     []ClaimInput `json:"claims"`
}

func (h *Handler) ValidateClaims(w http.ResponseWriter, r *http.Request) {
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", "INVALID_REQUEST")
		return
	}
	if req.ContractID == "" || len(req.Claims) == 0 {
		writeError(w, http.StatusBadRequest, "contract_id and claims are required", "MISSING_FIELDS")
		return
	}

	result, err := h.svc.ValidateClaims(r.Context(), req.ContractID, req.Claims)
	if err != nil {
		var notFound *NotFoundError
		if errors.As(err, &notFound) {
			writeError(w, http.StatusNotFound, "contract not found", "CONTRACT_NOT_FOUND")
			return
		}
		log.Printf("ERROR ValidateClaims: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error", "INTERNAL_ERROR")
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}
