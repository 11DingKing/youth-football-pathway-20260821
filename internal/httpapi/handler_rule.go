package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

func (s *Server) createDevelopmentPolicy(w http.ResponseWriter, r *http.Request) {
	var req service.CreateDevelopmentPolicyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeBadRequest(w, r, "invalid JSON: "+err.Error())
		return
	}
	development_policy, err := s.development_policySvc.CreateDevelopmentPolicy(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, development_policy)
}

func (s *Server) listDevelopmentPolicies(w http.ResponseWriter, r *http.Request) {
	development_policies, err := s.development_policySvc.ListDevelopmentPolicies(r.Context())
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"development_policies": development_policies, "total": len(development_policies)})
}

func (s *Server) getDevelopmentPolicy(w http.ResponseWriter, r *http.Request) {
	versionStr := chi.URLParam(r, "version")
	version, err := strconv.Atoi(versionStr)
	if err != nil {
		writeBadRequest(w, r, "invalid development_policy version")
		return
	}
	development_policy, err := s.development_policySvc.GetDevelopmentPolicy(r.Context(), version)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, development_policy)
}
