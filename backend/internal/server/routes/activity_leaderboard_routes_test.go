package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	servermiddleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestActivityLeaderboardSettingsRoutesRequireAdminAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlers := &handler.Handlers{ActivityCampaigns: handler.NewActivityCampaignHandler(nil, nil), Shake: handler.NewShakeHandler(nil, nil, nil, nil), Admin: &handler.AdminHandlers{Setting: adminhandler.NewSettingHandler(nil, nil, nil, nil, nil, nil, nil)}}
	adminAuth := servermiddleware.AdminAuthMiddleware(func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			servermiddleware.AbortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization required")
			return
		}
		servermiddleware.AbortWithError(c, http.StatusForbidden, "FORBIDDEN", "Admin access required")
	})
	auditLog := servermiddleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	stepUp := servermiddleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() })
	RegisterAdminRoutes(router.Group("/api/v1"), handlers, adminAuth, auditLog, stepUp, nil, nil)

	for _, endpoint := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/settings/activity-leaderboard"},
		{http.MethodPut, "/api/v1/admin/settings/activity-leaderboard"},
		{http.MethodGet, "/api/v1/admin/activities/leaderboard"},
		{http.MethodGet, "/api/v1/admin/activities/leaderboard/export"},
		{http.MethodGet, "/api/v1/admin/activities/leaderboard/config"},
		{http.MethodPost, "/api/v1/admin/activities/leaderboard/settlements"},
		{http.MethodGet, "/api/v1/admin/activities/campaigns/double11-2026-wave1"},
		{http.MethodPut, "/api/v1/admin/activities/campaigns/double11-2026-wave1"},
		{http.MethodGet, "/api/v1/admin/activities/campaigns/double11-2026-wave1/rewards/1/quiz"},
		{http.MethodGet, "/api/v1/admin/shake/campaigns"},
		{http.MethodPost, "/api/v1/admin/shake/campaigns"},
		{http.MethodPut, "/api/v1/admin/shake/campaigns/x"},
		{http.MethodPost, "/api/v1/admin/shake/campaigns/x/grants"},
		{http.MethodGet, "/api/v1/admin/shake/campaigns/x/batches"},
		{http.MethodPost, "/api/v1/admin/shake/campaigns/x/batches/preview"},
		{http.MethodPost, "/api/v1/admin/shake/campaigns/x/batches/y/confirm"},
		{http.MethodPost, "/api/v1/admin/shake/campaigns/x/batches/y/revoke"},
		{http.MethodPost, "/api/v1/admin/shake/draws/1/void"},
		{http.MethodPost, "/api/v1/admin/shake/reward-jobs"},
	} {
		method, path := endpoint.method, endpoint.path
		for _, tc := range []struct {
			name       string
			auth       string
			wantStatus int
		}{
			{name: "unauthenticated", wantStatus: http.StatusUnauthorized},
			{name: "non-admin", auth: "Bearer user-token", wantStatus: http.StatusForbidden},
		} {
			t.Run(method+path+"/"+tc.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(method, path, nil)
				if tc.auth != "" {
					request.Header.Set("Authorization", tc.auth)
				}
				router.ServeHTTP(recorder, request)
				require.Equal(t, tc.wantStatus, recorder.Code)
			})
		}
	}
}
