//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type agentHandlerRepoStub struct {
	service.AgentRepository
	queried []int64
}

func (r *agentHandlerRepoStub) Exists(_ context.Context, userID int64) (bool, error) {
	return userID != 99, nil
}

func (r *agentHandlerRepoStub) ListLedger(_ context.Context, userID int64, _, _ int) ([]service.AgentLedgerEntry, int64, error) {
	r.queried = append(r.queried, userID)
	return []service.AgentLedgerEntry{}, 0, nil
}

func TestAgentHandler_UsesOnlySessionUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		name       string
		sessionID  int64
		wantStatus int
		wantQuery  []int64
	}{
		{"代理只能查自己", 7, http.StatusOK, []int64{7}},
		{"非代理被拒绝", 99, http.StatusForbidden, nil},
		{"未登录被拒绝", 0, http.StatusUnauthorized, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &agentHandlerRepoStub{}
			h := NewAgentHandler(service.NewAgentService(repo, nil, nil))
			router := gin.New()
			router.GET("/agent/ledger", func(c *gin.Context) {
				if tt.sessionID != 0 {
					c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: tt.sessionID})
				}
				h.ListLedger(c)
			})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/agent/ledger?user_id=8&agent_id=8", nil))
			require.Equal(t, tt.wantStatus, rec.Code)
			require.Equal(t, tt.wantQuery, repo.queried)
		})
	}
}
