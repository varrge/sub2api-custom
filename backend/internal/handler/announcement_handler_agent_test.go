//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type agentAnnouncementRepoStub struct {
	service.AgentRepository
	readAt *time.Time
}

func (*agentAnnouncementRepoStub) ListSites(context.Context) (map[string]service.AgentSite, error) {
	return map[string]service.AgentSite{
		"shop.example.com":  {AgentID: 7, SiteName: "代理站"},
		"quiet.example.com": {AgentID: 8, SiteName: "没发公告"},
		"plain.example.com": {AgentID: 9},
	}, nil
}

func (r *agentAnnouncementRepoStub) SiteAnnouncement(_ context.Context, agentID, _ int64) (*service.UserAnnouncement, error) {
	if agentID != 7 {
		return nil, nil
	}
	return &service.UserAnnouncement{Announcement: service.Announcement{ID: 3, Title: "代理公告"}, ReadAt: r.readAt}, nil
}

func (r *agentAnnouncementRepoStub) MarkSiteAnnouncementRead(_ context.Context, agentID, _, announcementID int64) error {
	if agentID != 7 || announcementID != 3 {
		return service.ErrAnnouncementNotFound
	}
	now := time.Now()
	r.readAt = &now
	return nil
}

type mainAnnouncementRepoStub struct{ service.AnnouncementRepository }

var mainAnnouncement = service.Announcement{ID: 1, Title: "主站公告", Status: service.AnnouncementStatusActive}

func (mainAnnouncementRepoStub) ListActive(context.Context, time.Time) ([]service.Announcement, error) {
	return []service.Announcement{mainAnnouncement}, nil
}

func (mainAnnouncementRepoStub) GetByID(_ context.Context, id int64) (*service.Announcement, error) {
	if id != mainAnnouncement.ID {
		return nil, service.ErrAnnouncementNotFound
	}
	a := mainAnnouncement
	return &a, nil
}

type mainAnnouncementReadRepoStub struct {
	service.AnnouncementReadRepository
	read []int64
}

func (*mainAnnouncementReadRepoStub) GetReadMapByUser(context.Context, int64, []int64) (map[int64]time.Time, error) {
	return nil, nil
}

func (r *mainAnnouncementReadRepoStub) MarkRead(_ context.Context, announcementID, _ int64, _ time.Time) error {
	r.read = append(r.read, announcementID)
	return nil
}

type announcementUserRepoStub struct{ service.UserRepository }

func (announcementUserRepoStub) GetByID(_ context.Context, id int64) (*service.User, error) {
	return &service.User{ID: id}, nil
}

type announcementSubRepoStub struct {
	service.UserSubscriptionRepository
}

func (announcementSubRepoStub) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

func TestAnnouncements_AgentDomainShowsOnlyAgentAnnouncement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mainReads := &mainAnnouncementReadRepoStub{}
	h := NewAnnouncementHandler(service.NewAnnouncementService(
		mainAnnouncementRepoStub{}, mainReads, announcementUserRepoStub{}, announcementSubRepoStub{}))
	h.agentService = service.NewAgentService(&agentAnnouncementRepoStub{}, nil, nil)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 11})
	})
	router.GET("/announcements", h.List)
	router.POST("/announcements/:id/read", h.MarkRead)
	do := func(method, url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		return w
	}
	titles := func(url string) []string {
		w := do(http.MethodGet, url)
		require.Equal(t, http.StatusOK, w.Code)
		var got struct {
			Data []dto.UserAnnouncement `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.NotNil(t, got.Data, "没有公告时也要返回空数组")
		result := []string{}
		for _, a := range got.Data {
			result = append(result, a.Title)
		}
		return result
	}

	require.Equal(t, []string{"主站公告"}, titles("http://main.example.com/announcements"))
	require.Equal(t, []string{"主站公告"}, titles("http://plain.example.com/announcements"), "没设置品牌时跟随主站")
	require.Equal(t, []string{"代理公告"}, titles("http://shop.example.com/announcements"))
	require.Empty(t, titles("http://quiet.example.com/announcements"), "代理没发公告时不显示主站的")

	require.Equal(t, http.StatusNotFound, do(http.MethodPost, "http://shop.example.com/announcements/1/read").Code, "编号按域名解释，不会标记到主站公告")
	require.Equal(t, http.StatusOK, do(http.MethodPost, "http://shop.example.com/announcements/3/read").Code)
	require.Empty(t, titles("http://shop.example.com/announcements?unread_only=1"))
	require.Equal(t, []string{"代理公告"}, titles("http://shop.example.com/announcements"))
	require.Empty(t, mainReads.read)
	require.Equal(t, http.StatusOK, do(http.MethodPost, "http://main.example.com/announcements/1/read").Code)
	require.Equal(t, []int64{1}, mainReads.read)
}
