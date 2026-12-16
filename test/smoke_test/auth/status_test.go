package auth

import (
	"context"
	"fmt"
	"testing"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd"
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/auth/status"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/test/testutils"

	"github.com/stretchr/testify/require"
)

func TestAuthStatus(t *testing.T) {
	testutils.SmokeTest(t)
	t.Setenv(config.OmnistrateAPIKeyEnv, "")

	ctx := context.TODO()

	require := require.New(t)
	defer testutils.Cleanup()

	// FAIL: status without login
	cmd.RootCmd.SetArgs([]string{"logout"})
	require.NoError(cmd.RootCmd.ExecuteContext(ctx))

	cmd.RootCmd.SetArgs([]string{"auth", "status"})
	require.ErrorIs(cmd.RootCmd.ExecuteContext(ctx), status.ErrNotLoggedIn)

	// PASS: status after login
	testEmail, testPassword, err := testutils.GetTestAccount()
	require.NoError(err)

	cmd.RootCmd.SetArgs([]string{"login", fmt.Sprintf("--email=%s", testEmail), fmt.Sprintf("--password=%s", testPassword)})
	require.NoError(cmd.RootCmd.ExecuteContext(ctx))

	cmd.RootCmd.SetArgs([]string{"auth", "status"})
	require.NoError(cmd.RootCmd.ExecuteContext(ctx))

	cmd.RootCmd.SetArgs([]string{"auth", "status", "--output=json"})
	require.NoError(cmd.RootCmd.ExecuteContext(ctx))

	// FAIL: status after logout
	cmd.RootCmd.SetArgs([]string{"logout"})
	require.NoError(cmd.RootCmd.ExecuteContext(ctx))

	cmd.RootCmd.SetArgs([]string{"auth", "status", "--output=json"})
	require.ErrorIs(cmd.RootCmd.ExecuteContext(ctx), status.ErrNotLoggedIn)
}
