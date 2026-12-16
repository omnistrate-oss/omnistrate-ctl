package status

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/model"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	openapiclient "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
	"github.com/spf13/cobra"
)

const (
	AuthMethodNone       = "none"
	AuthMethodConfigFile = "config file"
	AuthMethodAPIKeyEnv  = config.OmnistrateAPIKeyEnv

	statusExample = `# Show the current authentication status
omnistrate-ctl auth status

# Show the status as JSON
omnistrate-ctl auth status -o json`
)

// ErrNotLoggedIn is returned when no valid credentials are available, so
// that the command exits with a non-zero status.
var ErrNotLoggedIn = errors.New("not logged in")

// Cmd represents the auth status command.
var Cmd = &cobra.Command{
	Use:   "status [flags]",
	Short: "Show the current authentication status",
	Long: `The status command reports whether omnistrate-ctl is authenticated, which
credentials it uses, and the user and organization they belong to.

The command checks the credentials stored by 'omnistrate-ctl login' first. When
the stored access token has expired and a refresh token is stored, the command
refreshes the access token and saves it, in the same way as any other command.
When no stored credentials are usable and OMNISTRATE_API_KEY is set, the command
checks the API key without saving a token.

The command never prompts for a login. It exits with status 0 when the
credentials are valid and with status 1 otherwise.`,
	Example:      statusExample,
	RunE:         runStatus,
	SilenceUsage: true,
}

// deps holds the functions that runStatus uses to read credentials and call
// the API. Tests replace them.
type deps struct {
	lookupAuthConfig func() (config.AuthConfig, error)
	saveAuthConfig   func(config.AuthConfig) error
	apiKey           func() string
	describeUser     func(ctx context.Context, token string) (*openapiclient.DescribeUserResult, error)
	refreshToken     func(ctx context.Context, refreshToken string) (dataaccess.LoginResult, error)
	loginWithAPIKey  func(ctx context.Context, apiKey string) (dataaccess.LoginResult, error)
	now              func() time.Time
}

var defaultDeps = deps{
	lookupAuthConfig: config.LookupAuthConfig,
	saveAuthConfig:   config.CreateOrUpdateAuthConfig,
	apiKey:           config.GetAPIKey,
	describeUser:     dataaccess.DescribeUser,
	refreshToken:     dataaccess.RefreshToken,
	loginWithAPIKey:  dataaccess.LoginWithAPIKey,
	now:              time.Now,
}

func runStatus(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	output, _ := cmd.Flags().GetString("output")

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	status := getStatus(ctx, defaultDeps)

	if err := utils.PrintTextTableJsonOutput(output, status); err != nil {
		utils.PrintError(err)
		return err
	}

	if !status.LoggedIn {
		return ErrNotLoggedIn
	}
	return nil
}

// getStatus works out the authentication status without prompting.
func getStatus(ctx context.Context, d deps) model.AuthStatus {
	status := model.AuthStatus{
		AuthMethod: AuthMethodNone,
		APIHost:    fmt.Sprintf("%s://%s", config.GetHostScheme(), config.GetHost()),
		ConfigFile: filepath.Join(config.ConfigDir(), config.DefaultFile),
	}

	storedErr := checkStoredCredentials(ctx, d, &status)
	if status.LoggedIn {
		return status
	}

	if apiKey := d.apiKey(); apiKey != "" {
		result, err := d.loginWithAPIKey(ctx, apiKey)
		if err != nil {
			status.Message = fmt.Sprintf("%s is set but the signin exchange failed: %v", config.OmnistrateAPIKeyEnv, err)
			return status
		}
		if err := describe(ctx, d, result.JWTToken, &status); err != nil {
			status.Message = fmt.Sprintf("%s is set but the exchanged token could not be verified: %v", config.OmnistrateAPIKeyEnv, err)
			return status
		}
		status.AuthMethod = AuthMethodAPIKeyEnv
		return status
	}

	if storedErr != nil {
		status.Message = storedErr.Error()
	}
	return status
}

// checkStoredCredentials validates the credentials in the config file and
// fills in status. It returns the reason when they cannot be used.
func checkStoredCredentials(ctx context.Context, d deps, status *model.AuthStatus) error {
	authConfig, err := d.lookupAuthConfig()
	if err != nil {
		if errors.Is(err, config.ErrConfigFileNotFound) || errors.Is(err, config.ErrAuthConfigNotFound) {
			return errors.New("no stored credentials; run 'omnistrate-ctl login' to log in")
		}
		return fmt.Errorf("failed to read stored credentials: %w", err)
	}

	status.RefreshTokenStored = authConfig.RefreshToken != ""
	token := authConfig.Token

	if isExpired(token, d.now()) {
		if authConfig.RefreshToken == "" {
			return errors.New("the stored access token has expired and no refresh token is stored; run 'omnistrate-ctl login' to log in again")
		}
		token, err = refresh(ctx, d, authConfig.RefreshToken)
		if err != nil {
			return fmt.Errorf("the stored access token has expired and the refresh failed: %w; run 'omnistrate-ctl login' to log in again", err)
		}
	}

	if err := describe(ctx, d, token, status); err != nil {
		return fmt.Errorf("the stored access token could not be verified: %w; run 'omnistrate-ctl login' to log in again", err)
	}
	status.AuthMethod = AuthMethodConfigFile
	return nil
}

func isExpired(token string, now time.Time) bool {
	expiry, ok := config.TokenExpiry(token)
	if !ok {
		return true
	}
	return !now.Add(config.TokenRefreshMargin).Before(expiry)
}

func refresh(ctx context.Context, d deps, refreshToken string) (string, error) {
	result, err := d.refreshToken(ctx, refreshToken)
	if err != nil {
		return "", err
	}
	if result.JWTToken == "" {
		return "", errors.New("refresh response missing jwt token")
	}

	persistedRefreshToken := result.RefreshToken
	if persistedRefreshToken == "" {
		persistedRefreshToken = refreshToken
	}
	if err := d.saveAuthConfig(config.AuthConfig{Token: result.JWTToken, RefreshToken: persistedRefreshToken}); err != nil {
		return "", fmt.Errorf("failed to save refreshed token: %w", err)
	}
	return result.JWTToken, nil
}

// describe calls the API with token and copies the user details into status.
func describe(ctx context.Context, d deps, token string, status *model.AuthStatus) error {
	user, err := d.describeUser(ctx, token)
	if err != nil {
		return err
	}

	status.LoggedIn = true
	status.Message = ""
	status.UserID = user.Id
	status.Email = user.GetEmail()
	status.Name = user.GetName()
	status.OrgName = user.GetOrgName()
	status.OrgID = user.GetOrgId()
	status.Role = user.GetRoleType()
	status.Plan = user.GetPlanName()
	if expiry, ok := config.TokenExpiry(token); ok {
		status.TokenExpiresAt = expiry.UTC().Format(time.RFC3339)
	}
	return nil
}
