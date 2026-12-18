package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupEvaluationRoutesRequireAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	v1 := router.Group("/api/v1")
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{}, GroupEvaluation: &handler.GroupEvaluationHandler{}}
	deny := func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) }
	audit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	stepUp := middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() })
	RegisterAdminRoutes(v1, handlers, deny, audit, stepUp, nil, nil)
	RegisterUserRoutes(v1, handlers, deny, audit, nil, nil, stepUp)
	for _, prefix := range []string{"/api/v1/admin/group-evaluations", "/api/v1/group-evaluations"} {
		for _, path := range []string{"", "/5", "/5/records/42/verify"} {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, prefix+path, nil))
			require.Equal(t, http.StatusUnauthorized, recorder.Code, prefix+path)
		}
	}
	for _, tc := range []struct{ method, path string }{{http.MethodPut, "/5"}, {http.MethodPost, "/5/run"}} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(tc.method, "/api/v1/admin/group-evaluations"+tc.path, nil))
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
	}
}
