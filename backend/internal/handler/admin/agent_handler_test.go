//go:build unit

package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type brandReviewRepoStub struct {
	service.AgentRepository
	approved []int64
	rejected map[int64]string
}

func (r *brandReviewRepoStub) ApproveBrand(_ context.Context, id int64) error {
	if id != 7 {
		return service.ErrAgentBrandReviewStale
	}
	r.approved = append(r.approved, id)
	return nil
}

func (r *brandReviewRepoStub) RejectBrand(_ context.Context, id int64, reason string) error {
	r.rejected[id] = reason
	return nil
}

func TestAgentHandler_BrandReview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &brandReviewRepoStub{rejected: map[int64]string{}}
	h := NewAgentHandler(service.NewAgentService(repo, nil, nil))
	router := gin.New()
	router.POST("/brand-reviews/:id/approve", h.ApproveBrand)
	router.POST("/brand-reviews/:id/reject", h.RejectBrand)
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		return rec
	}

	require.Equal(t, http.StatusOK, post("/brand-reviews/7/approve", "").Code)
	require.Equal(t, []int64{7}, repo.approved)
	stale := post("/brand-reviews/8/approve", "")
	require.Equal(t, http.StatusConflict, stale.Code)
	require.Contains(t, stale.Body.String(), "AGENT_BRAND_REVIEW_STALE")
	require.Equal(t, http.StatusBadRequest, post("/brand-reviews/abc/approve", "").Code)

	require.Equal(t, http.StatusBadRequest, post("/brand-reviews/7/reject", `{"reason":"  "}`).Code, "驳回必须写原因")
	require.Empty(t, repo.rejected)
	require.Equal(t, http.StatusOK, post("/brand-reviews/7/reject", `{"reason":" 冒充主站 "}`).Code)
	require.Equal(t, map[int64]string{7: "冒充主站"}, repo.rejected)
}
