//go:build (linux || darwin || freebsd || netbsd || openbsd) && unit

package graceful_test

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/graceful"
	"github.com/stretchr/testify/require"
)

func TestCustomSupervisorRequiresExplicitOptIn(t *testing.T) {
	for _, tc := range []struct {
		name, disabled, worker string
		want                   bool
	}{
		{"default standalone", "", "", false},
		{"explicit standalone", "1", "", false},
		{"opt in", "0", "", true},
		{"worker never supervises", "0", "1", false},
		{"invalid value stays standalone", "invalid", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(graceful.NoSupervisorEnv, tc.disabled)
			t.Setenv(graceful.WorkerEnv, tc.worker)
			require.Equal(t, tc.want, graceful.ShouldSupervise())
		})
	}
}
