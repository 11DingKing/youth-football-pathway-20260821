package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/11DingKing/youth-football-pathway-20260821/internal/applog"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/auth"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/config"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/domain"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/httpapi"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/repo"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/scheduler"
	"github.com/11DingKing/youth-football-pathway-20260821/internal/service"
)

func setupHTTPTest(t *testing.T) (*httptest.Server, *repo.Store, *clock.Mock) {
	return setupHTTPTestWithAuth(t, false)
}

func setupHTTPTestWithAuth(t *testing.T, authRequired bool) (*httptest.Server, *repo.Store, *clock.Mock) {
	ts, st, clk, _ := setupHTTPTestServer(t, authRequired)
	return ts, st, clk
}

func setupHTTPTestServer(t *testing.T, authRequired bool) (*httptest.Server, *repo.Store, *clock.Mock, *httpapi.Server) {
	t.Helper()
	clk := clock.NewMock()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := repo.New(ctx, dir, clk, 1024*1024, true)
	require.NoError(t, err)
	t.Cleanup(func() { st.Close() })

	development_policySvc := service.NewDevelopmentPolicyService(st, clk)
	_, err = development_policySvc.CreateDevelopmentPolicy(ctx, service.CreateDevelopmentPolicyRequest{
		Name:        "default-development_policy",
		LeadProgram: "general-bureau",
		IsDefault:   true,
		CreatedBy:   "test",
	})
	require.NoError(t, err)

	cfg := config.Defaults()
	cfg.Auth.BootstrapUsers = []config.AuthBootstrapUser{
		{ID: "u-regulator", Username: "regulator", Password: "test-regulator-password", Role: string(auth.RoleRegulator)},
		{ID: "u-prosecutor", Username: "coach", Password: "test-prosecutor-password", Role: string(auth.RoleCoach)},
		{ID: "u-counselor", Username: "coordinator", Password: "test-counselor-password", Role: string(auth.RoleCoordinator)},
	}
	cfg.Storage.DataDir = dir
	cfg.Auth.Required = authRequired
	logger := applog.New("error", "json")
	httpSrv := httpapi.New(cfg, st, clk, logger, nil)
	sched := scheduler.New(clk, httpSrv.EscSvc(), st, cfg.Scheduler, logger)
	require.NoError(t, sched.Start(context.Background()))
	httpSrv.SetScheduler(sched)
	require.NoError(t, httpSrv.ReevalWorker().Start(context.Background()))
	t.Cleanup(func() { httpSrv.ReevalWorker().Stop() })
	t.Cleanup(func() { sched.Stop() })

	ts := httptest.NewServer(httpSrv.Handler())
	t.Cleanup(func() { ts.Close() })
	return ts, st, clk, httpSrv
}

func postJSONWithToken(t *testing.T, ts *httptest.Server, path, token string, body any) *http.Response {
	t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func postJSON(t *testing.T, ts *httptest.Server, path, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
	require.NoError(t, err)
	return resp
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	resp.Body.Close()
	return data
}

func TestCoordinator_RegisterAthlete(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	resp := postJSON(t, ts, "/api/athletes",
		`{"external_ref":"REF-HTTP-001","title":"HTTP Test","submitted_by":"user1"}`)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	var athlete domain.Athlete
	require.NoError(t, json.Unmarshal(readBody(t, resp), &athlete))
	assert.Equal(t, "HTTP Test", athlete.Title)
	assert.Equal(t, domain.StatusPlaced, athlete.Status)
	assert.Equal(t, "general-bureau", athlete.LeadProgram)
}

func TestCoordinator_HealthzReady(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	resp, err := http.Get(ts.URL + "/healthz")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	resp2, err := http.Get(ts.URL + "/readyz")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	var readyz map[string]any
	require.NoError(t, json.Unmarshal(readBody(t, resp2), &readyz))
	assert.Equal(t, "ready", readyz["status"])
}

func TestCoordinator_ReadinessTracksStoppedWorker(t *testing.T) {
	ts, _, _, app := setupHTTPTestServer(t, false)
	first, err := http.Get(ts.URL + "/readyz")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, first.StatusCode)
	first.Body.Close()

	app.ReevalWorker().Stop()
	second, err := http.Get(ts.URL + "/readyz")
	require.NoError(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, second.StatusCode)
	var body map[string]any
	require.NoError(t, json.Unmarshal(readBody(t, second), &body))
	checks := body["checks"].(map[string]any)
	assert.Equal(t, "not started", checks["reeval_worker"])
}

func TestCoordinator_AuthLoginMeLogoutLifecycle(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)
	loginResp := postJSON(t, ts, "/api/auth/login", `{"username":"coach","password":"test-prosecutor-password"}`)
	require.Equal(t, http.StatusOK, loginResp.StatusCode)
	var login struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(readBody(t, loginResp), &login))
	require.NotEmpty(t, login.Token)

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/auth/me", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	meResp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, meResp.StatusCode)
	meResp.Body.Close()

	logoutReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/logout", nil)
	require.NoError(t, err)
	logoutReq.Header.Set("Authorization", "Bearer "+login.Token)
	logoutResp, err := http.DefaultClient.Do(logoutReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, logoutResp.StatusCode)
	logoutResp.Body.Close()

	req, err = http.NewRequest(http.MethodGet, ts.URL+"/api/auth/me", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	meResp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, meResp.StatusCode)
	meResp.Body.Close()
}

func TestCoordinator_TrainingCyclePointAndAthleteEnrollmentWorkflow(t *testing.T) {
	ts, _, clk := setupHTTPTestWithAuth(t, true)

	loginResp := postJSON(t, ts, "/api/auth/login", `{"username":"regulator","password":"test-regulator-password"}`)
	require.Equal(t, http.StatusOK, loginResp.StatusCode)
	var login struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(readBody(t, loginResp), &login))
	require.NotEmpty(t, login.Token)

	training_cycleResp := postJSONWithToken(t, ts, "/api/training_cycles", login.Token, map[string]any{
		"code":      "KM-QIXI-HTTP",
		"title":     "北京市青少年足球秋季培养周期",
		"theme":     "承滇风精神 抒云岭民意",
		"opens_at":  clk.Now().Add(-time.Hour),
		"closes_at": clk.Now().Add(14 * 24 * time.Hour),
		"actor":     "regulator-http",
	})
	require.Equal(t, http.StatusCreated, training_cycleResp.StatusCode)
	var training_cycle domain.TrainingCycle
	require.NoError(t, json.Unmarshal(readBody(t, training_cycleResp), &training_cycle))

	pointResp := postJSONWithToken(t, ts, "/api/training_cycles/"+training_cycle.ID+"/training-centers", login.Token, map[string]any{
		"district":    "西城区",
		"name":        "先农坛青训中心",
		"address":     "北京市西城区先农坛",
		"topic":       "城市青少年体能与运动表现分析",
		"daily_quota": 80,
		"actor":       "regulator-http",
	})
	require.Equal(t, http.StatusCreated, pointResp.StatusCode)
	var point domain.TrainingCenter
	require.NoError(t, json.Unmarshal(readBody(t, pointResp), &point))

	activateResp := postJSONWithToken(t, ts, "/api/training-centers/"+point.ID+"/activate", login.Token, map[string]any{"actor": "regulator-http"})
	require.Equal(t, http.StatusOK, activateResp.StatusCode)
	activateResp.Body.Close()

	openResp := postJSONWithToken(t, ts, "/api/training_cycles/"+training_cycle.ID+"/transition", login.Token, map[string]any{"status": "open", "actor": "regulator-http"})
	require.Equal(t, http.StatusOK, openResp.StatusCode)
	openResp.Body.Close()

	athleteResp := postJSONWithToken(t, ts, "/api/athletes", login.Token, map[string]any{
		"external_ref":       "KM-HTTP-20260819-001",
		"title":              "U13边后卫秋季培养档案",
		"description":        "在校学习正常，申请进入边后卫专项培养与赛事观察",
		"category":           "运动表现分析",
		"submitted_by":       "guardian-http",
		"training_center_id": point.ID,
	})
	require.Equal(t, http.StatusCreated, athleteResp.StatusCode)
	var athlete domain.Athlete
	require.NoError(t, json.Unmarshal(readBody(t, athleteResp), &athlete))

	intakeBody := map[string]any{
		"training_cycle_id":  training_cycle.ID,
		"training_center_id": point.ID,
		"idempotency_key":    "qixi-offline-001",
		"source":             "offline",
		"actor":              "point-clerk-http",
	}
	intakeResp := postJSONWithToken(t, ts, "/api/athletes/"+athlete.ID+"/intake", login.Token, intakeBody)
	require.Equal(t, http.StatusCreated, intakeResp.StatusCode)
	var first domain.AthleteEnrollment
	require.NoError(t, json.Unmarshal(readBody(t, intakeResp), &first))
	require.Equal(t, training_cycle.ID, first.TrainingCycleID)
	require.Equal(t, point.ID, first.TrainingCenterID)

	replayResp := postJSONWithToken(t, ts, "/api/athletes/"+athlete.ID+"/intake", login.Token, intakeBody)
	require.Equal(t, http.StatusCreated, replayResp.StatusCode)
	var replay domain.AthleteEnrollment
	require.NoError(t, json.Unmarshal(readBody(t, replayResp), &replay))
	assert.Equal(t, first.ID, replay.ID)
	assert.Equal(t, first.AcceptedAt, replay.AcceptedAt)
}

func TestCoordinator_ListAthletesPagination(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	for i := 0; i < 25; i++ {
		body := fmt.Sprintf(`{"external_ref":"REF-PAGE-%d","title":"Page Athlete %d","submitted_by":"user1"}`, i, i)
		resp := postJSON(t, ts, "/api/athletes", body)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		resp.Body.Close()
	}

	resp, err := http.Get(ts.URL + "/api/athletes?page_size=10&page_offset=0")
	require.NoError(t, err)

	var result map[string]any
	require.NoError(t, json.Unmarshal(readBody(t, resp), &result))
	assert.Equal(t, float64(25), result["total"])
	athletes := result["athletes"].([]any)
	assert.Len(t, athletes, 10)

	resp2, err := http.Get(ts.URL + "/api/athletes?page_size=10&page_offset=10")
	require.NoError(t, err)
	var result2 map[string]any
	require.NoError(t, json.Unmarshal(readBody(t, resp2), &result2))
	athletes2 := result2["athletes"].([]any)
	assert.Len(t, athletes2, 10)
	resp2.Body.Close()
}

func TestCoordinator_InvalidTransitionHTTP(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	resp := postJSON(t, ts, "/api/athletes",
		`{"external_ref":"REF-HTTP-TRANS","title":"Transition HTTP","submitted_by":"user1"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var athlete domain.Athlete
	json.Unmarshal(readBody(t, resp), &athlete)

	startResp, err := http.Post(ts.URL+"/api/athletes/"+athlete.ID+"/start?actor=u1", "application/json", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	startResp.Body.Close()

	completeResp, err := http.Post(ts.URL+"/api/athletes/"+athlete.ID+"/complete?actor=u1", "application/json", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, completeResp.StatusCode)
	completeResp.Body.Close()

	badResp, err := http.Post(ts.URL+"/api/athletes/"+athlete.ID+"/start?actor=u1", "application/json", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	assert.Equal(t, http.StatusConflict, badResp.StatusCode)

	var errResp map[string]any
	json.Unmarshal(readBody(t, badResp), &errResp)
	errBody := errResp["error"].(map[string]any)
	assert.Equal(t, "INVALID_TRANSITION", errBody["code"])
}

func TestCoordinator_GetAthleteDetail(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	resp := postJSON(t, ts, "/api/athletes",
		`{"external_ref":"REF-DETAIL-001","title":"Detail Test","submitted_by":"user1"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var athlete domain.Athlete
	json.Unmarshal(readBody(t, resp), &athlete)

	detailResp, err := http.Get(ts.URL + "/api/athletes/" + athlete.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, detailResp.StatusCode)

	var detail map[string]any
	json.Unmarshal(readBody(t, detailResp), &detail)
	assert.NotNil(t, detail["athlete"])
	assert.NotNil(t, detail["placements"])
}

func TestCoordinator_Backlog(t *testing.T) {
	ts, _, _ := setupHTTPTest(t)

	for i := 0; i < 3; i++ {
		body := fmt.Sprintf(`{"external_ref":"REF-BL-%d","title":"Backlog %d","submitted_by":"user1"}`, i, i)
		resp := postJSON(t, ts, "/api/athletes", body)
		resp.Body.Close()
	}

	resp, err := http.Get(ts.URL + "/api/stats/backlog")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var stats map[string]any
	json.Unmarshal(readBody(t, resp), &stats)
	assert.NotNil(t, stats["status_counts"])
}

func TestCoordinator_EscalationViaScheduler(t *testing.T) {
	ts, st, clk := setupHTTPTest(t)

	resp := postJSON(t, ts, "/api/athletes",
		`{"external_ref":"REF-ESC-HTTP","title":"Escalation HTTP","submitted_by":"user1"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var athlete domain.Athlete
	json.Unmarshal(readBody(t, resp), &athlete)

	startResp, err := http.Post(ts.URL+"/api/athletes/"+athlete.ID+"/start?actor=u1", "application/json", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	startResp.Body.Close()

	clk.Add(73 * time.Hour)

	escSvc := service.NewEscalationService(st, clk, 48*time.Hour, 3)
	_, err = escSvc.CheckAndEscalate(context.Background())
	require.NoError(t, err)

	detailResp, err := http.Get(ts.URL + "/api/athletes/" + athlete.ID)
	require.NoError(t, err)
	var detail map[string]any
	json.Unmarshal(readBody(t, detailResp), &detail)
	athleteMap := detail["athlete"].(map[string]any)
	assert.Equal(t, string(domain.StatusEscalated), athleteMap["status"])
}
