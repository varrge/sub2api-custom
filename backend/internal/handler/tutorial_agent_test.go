//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTutorialCatalogOnAgentDomain(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	settings := service.NewSettingService(nil, &config.Config{})
	service.NewAgentService(agentPricingRepoStub{}, nil, settings)
	h := NewTutorialHandler(db, settings)
	const catalog = `{"articles":[{"status":"published","markdown":"Main Site"}],"routes":[{"status":"published","url":"https://api.main.example.com"}]}`
	for _, host := range []string{"agent.example.com", "main.example.com"} {
		mock.ExpectQuery("SELECT revision,content").WillReturnRows(sqlmock.NewRows([]string{"revision", "content", "enabled"}).AddRow(2, []byte(catalog), true))
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "https://"+host+"/api/v1/tutorial", nil)
		h.Get(c)
		require.Equal(t, http.StatusOK, w.Code)
		if host == "agent.example.com" {
			require.Contains(t, w.Body.String(), `"articles":[]`)
			require.Contains(t, w.Body.String(), `"routes":[]`)
		} else {
			require.Contains(t, w.Body.String(), "Main Site")
			require.Contains(t, w.Body.String(), "https://api.main.example.com")
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
