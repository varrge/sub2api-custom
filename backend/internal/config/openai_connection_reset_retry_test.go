//go:build unit

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadOpenAIConnectionResetRetry(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		yaml    string
		env     string
		enabled bool
	}{
		{name: "default"},
		{name: "env_true", env: "true", enabled: true},
		{name: "env_false", env: "false"},
		{name: "yaml_true", yaml: "true", enabled: true},
		{name: "env_overrides_yaml", yaml: "true", env: "false"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			resetViperWithJWTSecret(t)
			t.Chdir(t.TempDir())
			t.Setenv("GATEWAY_OPENAI_CONNECTION_RESET_RETRY_ENABLED", testCase.env)
			if testCase.yaml != "" {
				configPath := filepath.Join(t.TempDir(), "config.yaml")
				require.NoError(t, os.WriteFile(configPath, []byte("gateway:\n  openai_connection_reset_retry_enabled: "+testCase.yaml+"\n"), 0600))
				t.Setenv("CONFIG_FILE", configPath)
			}
			cfg, err := Load()
			require.NoError(t, err)
			require.Equal(t, testCase.enabled, cfg.Gateway.OpenAIConnectionResetRetryEnabled)
		})
	}
}
