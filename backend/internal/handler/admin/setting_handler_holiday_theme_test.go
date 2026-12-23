package admin

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUpdateSettingsHolidayThemeWritableAndPreservedWhenOmitted(t *testing.T) {
	h, repo := newStepUpSwitchTestHandler(t, map[string]string{
		service.SettingKeyHolidayTheme: service.HolidayThemeDefault,
	})

	rec := doUpdateSettings(t, h, map[string]any{
		"holiday_theme": service.HolidayThemeChristmas,
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, service.HolidayThemeChristmas, repo.values[service.SettingKeyHolidayTheme])

	var payload struct {
		Data struct {
			HolidayTheme string `json:"holiday_theme"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Equal(t, service.HolidayThemeChristmas, payload.Data.HolidayTheme)

	// Omitting holiday_theme in a partial payload must preserve the existing theme.
	rec = doUpdateSettings(t, h, map[string]any{
		"site_name": "Festive Site",
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, service.HolidayThemeChristmas, repo.values[service.SettingKeyHolidayTheme])

	// Switching to new_year normalizes and persists cleanly.
	rec = doUpdateSettings(t, h, map[string]any{
		"holiday_theme": "new-year",
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, service.HolidayThemeNewYear, repo.values[service.SettingKeyHolidayTheme])
}

func TestDiffSettingsIncludesHolidayTheme(t *testing.T) {
	changed := diffSettings(
		&service.SystemSettings{HolidayTheme: service.HolidayThemeDefault},
		&service.SystemSettings{HolidayTheme: service.HolidayThemeChristmas},
		nil,
		nil,
		UpdateSettingsRequest{},
	)
	require.Contains(t, changed, service.SettingKeyHolidayTheme)
}
