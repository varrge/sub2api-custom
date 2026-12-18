package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupEvaluationChanshuiMigration(t *testing.T) {
	raw, err := FS.ReadFile("279_group_evaluation_chanshui.sql")
	require.NoError(t, err)
	sql := string(raw)
	for _, fragment := range []string{
		"DROP TRIGGER IF EXISTS group_evaluation_platform_change ON groups",
		"DROP FUNCTION IF EXISTS group_evaluation_stop_on_platform_change()",
		"DROP TABLE IF EXISTS group_evaluation_records",
		"ADD COLUMN IF NOT EXISTS api_key_encrypted TEXT NOT NULL DEFAULT ''",
		"ADD COLUMN IF NOT EXISTS api_key_masked VARCHAR(64) NOT NULL DEFAULT ''",
		"SET enabled = FALSE, automatic = FALSE, next_run_at = NULL",
		"WHERE api_key_encrypted = ''",
		"CREATE TABLE IF NOT EXISTS group_evaluation_rate_limit",
		"ON CONFLICT (id) DO NOTHING",
		"CREATE TABLE IF NOT EXISTS group_evaluation_audits",
		"REFERENCES groups(id) ON DELETE CASCADE",
		"ON group_evaluation_audits (group_id, created_at DESC, id DESC)",
	} {
		require.Contains(t, sql, fragment)
	}
	for _, column := range []string{"interval_seconds", "daily_limit"} {
		drop := strings.Index(sql, "DROP CONSTRAINT IF EXISTS group_evaluation_configs_"+column+"_check")
		normalize := strings.Index(sql, column+" = GREATEST(")
		check := strings.Index(sql, "ADD CHECK ("+column+" BETWEEN")
		require.GreaterOrEqual(t, drop, 0)
		require.Less(t, drop, normalize)
		require.Less(t, normalize, check)
	}
	require.NotContains(t, sql, "api_key TEXT")
	require.NotContains(t, sql, "platform = 'openai'")
}
