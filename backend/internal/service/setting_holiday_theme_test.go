//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestNormalizeHolidayTheme(t *testing.T) {
	require.Equal(t, HolidayThemeDefault, NormalizeHolidayTheme(""))
	require.Equal(t, HolidayThemeDefault, NormalizeHolidayTheme("default"))
	require.Equal(t, HolidayThemeDefault, NormalizeHolidayTheme("unknown"))
	require.Equal(t, HolidayThemeChristmas, NormalizeHolidayTheme("christmas"))
	require.Equal(t, HolidayThemeChristmas, NormalizeHolidayTheme("  CHRISTMAS  "))
	require.Equal(t, HolidayThemeNewYear, NormalizeHolidayTheme("new_year"))
	require.Equal(t, HolidayThemeNewYear, NormalizeHolidayTheme("new-year"))
	require.Equal(t, HolidayThemeNewYear, NormalizeHolidayTheme("newyear"))
}

func TestSettingService_GetPublicSettings_ExposesHolidayTheme(t *testing.T) {
	repo := &settingPublicRepoStub{
		values: map[string]string{
			SettingKeyHolidayTheme: "christmas",
		},
	}
	svc := NewSettingService(repo, &config.Config{})

	settings, err := svc.GetPublicSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, HolidayThemeChristmas, settings.HolidayTheme)

	injectedAny, err := svc.GetPublicSettingsForInjection(context.Background())
	require.NoError(t, err)
	injected, ok := injectedAny.(*PublicSettingsInjectionPayload)
	require.True(t, ok)
	require.Equal(t, HolidayThemeChristmas, injected.HolidayTheme)

	missingSettings, err := NewSettingService(&settingPublicRepoStub{values: map[string]string{}}, &config.Config{}).
		GetPublicSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, HolidayThemeDefault, missingSettings.HolidayTheme)
}

func TestSettingService_UpdateSettings_PersistsNormalizedHolidayTheme(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{HolidayTheme: "new-year"})
	require.NoError(t, err)
	require.Equal(t, HolidayThemeNewYear, repo.updates[SettingKeyHolidayTheme])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{HolidayTheme: "invalid"})
	require.NoError(t, err)
	require.Equal(t, HolidayThemeDefault, repo.updates[SettingKeyHolidayTheme])
}
