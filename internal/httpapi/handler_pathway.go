package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

func decodeBody(w http.ResponseWriter, r *http.Request, value any) bool {
	if err := json.NewDecoder(r.Body).Decode(value); err != nil {
		writeBadRequest(w, r, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (s *Server) createTrainingCycle(w http.ResponseWriter, r *http.Request) {
	var req service.CreateTrainingCycleRequest
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.CreateTrainingCycle(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listTrainingCycles(w http.ResponseWriter, r *http.Request) {
	status := domain.TrainingCycleStatus(r.URL.Query().Get("status"))
	athletes, total, err := s.store.ListTrainingCycles(r.Context(), status, parsePageSize(r), parsePageOffset(r))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, PaginatedResponse{Athletes: athletes, Total: total, PageSize: parsePageSize(r), PageOffset: parsePageOffset(r)})
}

func (s *Server) transitionTrainingCycle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status domain.TrainingCycleStatus `json:"status"`
		Actor  string                     `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.TransitionTrainingCycle(r.Context(), chi.URLParam(r, "id"), req.Status, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) addTrainingCenter(w http.ResponseWriter, r *http.Request) {
	var req service.AddTrainingCenterRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.TrainingCycleID = chi.URLParam(r, "id")
	result, err := s.pathwaySvc.AddTrainingCenter(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listTrainingCenters(w http.ResponseWriter, r *http.Request) {
	athletes, err := s.store.ListTrainingCenters(r.Context(), chi.URLParam(r, "id"), domain.TrainingCenterStatus(r.URL.Query().Get("status")))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athletes)
}

func (s *Server) activateTrainingCenter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Actor string `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.ActivateTrainingCenter(r.Context(), chi.URLParam(r, "id"), req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) enrollCoach(w http.ResponseWriter, r *http.Request) {
	var req service.EnrollCoachRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.TrainingCycleID = chi.URLParam(r, "id")
	result, err := s.pathwaySvc.EnrollCoach(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listCoaches(w http.ResponseWriter, r *http.Request) {
	athletes, err := s.store.ListCoaches(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("active") != "false")
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athletes)
}

func (s *Server) intakeAthlete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TrainingCycleID  string `json:"training_cycle_id"`
		TrainingCenterID string `json:"training_center_id"`
		IdempotencyKey   string `json:"idempotency_key"`
		Source           string `json:"source"`
		Actor            string `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.IntakeAthlete(r.Context(), chi.URLParam(r, "id"), req.TrainingCycleID, req.TrainingCenterID, req.IdempotencyKey, req.Source, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) assignAssessment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CoachID  string `json:"coach_id"`
		PanelKey string `json:"panel_key"`
		Actor    string `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.AssignAssessment(r.Context(), chi.URLParam(r, "id"), req.CoachID, req.PanelKey, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listAthleteAssessments(w http.ResponseWriter, r *http.Request) {
	athletes, err := s.store.ListAssessmentsByAthlete(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athletes)
}

func (s *Server) decideAssessment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Verdict domain.AssessmentVerdict `json:"verdict"`
		Notes   string                   `json:"notes"`
		Actor   string                   `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.DecideAssessment(r.Context(), chi.URLParam(r, "id"), req.Verdict, req.Notes, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) createDevelopmentPlan(w http.ResponseWriter, r *http.Request) {
	var req service.CreateDevelopmentPlanRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.AthleteID = chi.URLParam(r, "id")
	result, err := s.pathwaySvc.CreateDevelopmentPlan(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) listDevelopmentPlans(w http.ResponseWriter, r *http.Request) {
	athletes, err := s.store.ListDevelopmentPlansByAthlete(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, athletes)
}

func (s *Server) transitionDevelopmentPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status domain.DevelopmentPlanStatus `json:"status"`
		Actor  string                       `json:"actor"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.TransitionDevelopmentPlan(r.Context(), chi.URLParam(r, "id"), req.Status, req.Actor)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) proposePromotion(w http.ResponseWriter, r *http.Request) {
	var req service.ProposePromotionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.AthleteID = chi.URLParam(r, "id")
	result, err := s.pathwaySvc.ProposePromotion(r.Context(), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) verifyPromotion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Coach   string `json:"coach"`
		Publish bool   `json:"publish"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.VerifyPromotion(r.Context(), chi.URLParam(r, "id"), req.Coach, req.Publish)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) queueGuardianNotice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GuardianHash string `json:"guardian_hash"`
		Channel      string `json:"channel"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := s.pathwaySvc.QueueGuardianNotice(r.Context(), chi.URLParam(r, "id"), req.GuardianHash, req.Channel)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}
