package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

func (s *Server) registerAthlete(w http.ResponseWriter, r *http.Request) {
	var req service.RegisterAthleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeBadRequest(w, r, "invalid JSON: "+err.Error())
		return
	}
	athlete, err := s.athleteSvc.Register(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, athlete)
}

func (s *Server) listAthletes(w http.ResponseWriter, r *http.Request) {
	filter := parseAthleteFilter(r)
	athletes, total, err := s.querySvc.ListAthletes(r.Context(), filter)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, PaginatedResponse{
		Athletes: athletes, Total: total,
		PageSize: filter.PageSize, PageOffset: filter.PageOffset,
	})
}

func (s *Server) getAthleteDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		writeBadRequest(w, r, "athlete id required")
		return
	}
	detail, err := s.querySvc.GetAthleteDetail(r.Context(), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) modifyAthlete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		writeBadRequest(w, r, "athlete id required")
		return
	}
	var req service.ModifyAthleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeBadRequest(w, r, "invalid JSON: "+err.Error())
		return
	}
	athlete, err := s.athleteSvc.Modify(r.Context(), id, req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (s *Server) startProcessing(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	actor := r.URL.Query().Get("actor")
	if actor == "" {
		actor = "unknown"
	}
	athlete, err := s.athleteSvc.StartProcessingForHTTP(r.Context(), id, actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (s *Server) returnForCorrection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Reason string `json:"reason"`
		Actor  string `json:"actor"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Actor == "" {
		req.Actor = "unknown"
	}
	athlete, err := s.athleteSvc.ReturnForCorrection(r.Context(), id, req.Reason, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (s *Server) resubmitAthlete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	actor := r.URL.Query().Get("actor")
	if actor == "" {
		actor = "unknown"
	}
	athlete, err := s.athleteSvc.Resubmit(r.Context(), id, actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (s *Server) cancelAthlete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Reason string `json:"reason"`
		Actor  string `json:"actor"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Actor == "" {
		req.Actor = "unknown"
	}
	athlete, err := s.athleteSvc.Cancel(r.Context(), id, req.Reason, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func (s *Server) completeAthlete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	actor := r.URL.Query().Get("actor")
	if actor == "" {
		actor = "unknown"
	}
	athlete, err := s.athleteSvc.Complete(r.Context(), id, actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athlete)
}

func parseAthleteFilter(r *http.Request) domain.AthleteFilter {
	filter := domain.AthleteFilter{
		Status:           domain.AthleteStatus(r.URL.Query().Get("status")),
		LeadProgram:      r.URL.Query().Get("lead_program"),
		TrainingCenterID: r.URL.Query().Get("training_center_id"),
		RegisteredBy:     r.URL.Query().Get("submitted_by"),
		PageSize:         parsePageSize(r),
		PageOffset:       parsePageOffset(r),
		OverdueOnly:      r.URL.Query().Get("overdue") == "true",
	}
	if from := r.URL.Query().Get("from"); from != "" {
		if t, err := time.Parse(time.RFC3339, from); err == nil {
			filter.From = t
		}
	}
	if to := r.URL.Query().Get("to"); to != "" {
		if t, err := time.Parse(time.RFC3339, to); err == nil {
			filter.To = t
		}
	}
	return filter
}
