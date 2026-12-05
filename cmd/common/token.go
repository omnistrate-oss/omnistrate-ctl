package common

import (
	"context"
	"os"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/auth/login"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/pkg/errors"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

func GetTokenWithLogin() (token string, err error) {
	token, err = config.GetToken()
	if err != nil && !errors.Is(err, config.ErrAuthConfigNotFound) && !errors.Is(err, config.ErrConfigFileNotFound) {
		return
	}

	ctx := context.Background()
	sessionExpired := false

	// If token is present, check if it's expired locally before making a network call
	if token != "" {
		if shouldRefreshToken(token) {
			// Token expired or about to expire — try refresh
			newToken, refreshErr := tryRefreshToken(ctx)
			if refreshErr == nil {
				return newToken, nil
			}
			log.Debug().Err(refreshErr).Msg("Token refresh failed, will re-authenticate")
			// Another omctl process sharing this config may have refreshed already.
			if rotated, ok := storedTokenIfRotated(token); ok {
				return rotated, nil
			}
			// Keep the stored config: a failed refresh must not log other processes out.
			sessionExpired = true
			token = ""
			// Fall through to env-var exchange or interactive login below
		} else {
			// Token still valid locally, verify with server
			_, err = dataaccess.DescribeUser(ctx, token)
			if err != nil {
				// Server rejected — try refresh before prompting login
				newToken, refreshErr := tryRefreshToken(ctx)
				if refreshErr == nil {
					return newToken, nil
				}
				if rotated, ok := storedTokenIfRotated(token); ok {
					return rotated, nil
				}
				sessionExpired = true
				token = ""
			} else {
				return
			}
		}
	}

	// If OMNISTRATE_API_KEY is set, exchange it for a JWT transparently
	// without requiring an explicit `login` call.
	if envKey := config.GetAPIKey(); envKey != "" {
		return exchangeAPIKeyEnv(ctx, envKey)
	}

	// In non-interactive environments (no TTY), return a clear error
	// instead of attempting an interactive login prompt that would fail
	// with "huh: could not open a new TTY".
	if !fileIsTerminal(os.Stdin) {
		if sessionExpired {
			err = errors.New("session expired and no TTY available for interactive login; please run 'omnistrate-ctl login' again, set OMNISTRATE_API_KEY, or use --api-key-stdin")
			return
		}
		err = errors.New("not logged in and no TTY available for interactive login; please run 'omnistrate-ctl login' first, set OMNISTRATE_API_KEY, or use --api-key-stdin")
		return
	}

	// Run login command (if no token or token was invalid)
	err = login.RunLogin(login.LoginCmd, []string{})
	if err != nil {
		return
	}

	token, err = config.GetToken()
	if err != nil {
		return
	}

	return
}

// exchangeAPIKeyEnv performs a signin-exchange using the OMNISTRATE_API_KEY
// env var and persists the resulting JWT so subsequent calls in the same
// process reuse it.
func exchangeAPIKeyEnv(ctx context.Context, apiKey string) (string, error) {
	result, err := dataaccess.LoginWithAPIKey(ctx, apiKey)
	if err != nil {
		return "", errors.Wrap(err, config.OmnistrateAPIKeyEnv+" signin-exchange failed")
	}

	authConfig := config.AuthConfig{
		Token:        result.JWTToken,
		RefreshToken: result.RefreshToken,
	}
	if err := config.CreateOrUpdateAuthConfig(authConfig); err != nil {
		return "", err
	}

	return result.JWTToken, nil
}

// storedTokenIfRotated returns the token currently stored in the config when it differs
// from oldToken and is still usable, which means another process refreshed the session.
func storedTokenIfRotated(oldToken string) (string, bool) {
	current, err := config.GetToken()
	if err != nil || current == "" || current == oldToken {
		return "", false
	}
	if shouldRefreshToken(current) {
		return "", false
	}
	return current, true
}

func shouldRefreshToken(token string) bool {
	return config.IsTokenExpired(token, config.TokenRefreshMargin)
}

// tryRefreshToken attempts to exchange the stored refresh token for a new JWT.
func tryRefreshToken(ctx context.Context) (string, error) {
	refreshToken, err := config.GetRefreshToken()
	if err != nil {
		return "", err
	}

	result, err := dataaccess.RefreshToken(ctx, refreshToken)
	if err != nil {
		return "", err
	}

	if result.JWTToken == "" {
		return "", errors.New("refresh response missing jwt token")
	}

	// Preserve the existing refresh token if the server didn't return a new one
	persistedRefreshToken := result.RefreshToken
	if persistedRefreshToken == "" {
		persistedRefreshToken = refreshToken
	}

	authConfig := config.AuthConfig{
		Token:        result.JWTToken,
		RefreshToken: persistedRefreshToken,
	}
	if err := config.CreateOrUpdateAuthConfig(authConfig); err != nil {
		return "", err
	}

	return result.JWTToken, nil
}

// fileIsTerminal reports whether the given file is connected to a terminal.
// It guards against fd values that exceed math.MaxInt (which can happen on
// some platforms) by returning false in that case.
func fileIsTerminal(file *os.File) bool {
	if file == nil {
		return false
	}

	fd := file.Fd()
	if fd > uintptr(^uint(0)>>1) {
		return false
	}

	return term.IsTerminal(int(fd))
}
