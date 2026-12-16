package status

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	openapiclient "github.com/omnistrate-oss/omnistrate-sdk-go/v1"
	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func makeToken(exp time.Time) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, exp.Unix())))
	return header + "." + payload + ".sig"
}

func testUser() *openapiclient.DescribeUserResult {
	email := "user@example.com"
	name := "Test User"
	orgName := "Example Org"
	orgID := "org-123"
	role := "root"
	plan := "Pro"
	return &openapiclient.DescribeUserResult{
		Id:       "user-123",
		Email:    &email,
		Name:     &name,
		OrgName:  &orgName,
		OrgId:    &orgID,
		RoleType: &role,
		PlanName: &plan,
	}
}

func baseDeps() deps {
	return deps{
		lookupAuthConfig: func() (config.AuthConfig, error) { return config.AuthConfig{}, config.ErrAuthConfigNotFound },
		saveAuthConfig:   func(config.AuthConfig) error { return nil },
		apiKey:           func() string { return "" },
		describeUser: func(context.Context, string) (*openapiclient.DescribeUserResult, error) {
			return testUser(), nil
		},
		refreshToken: func(context.Context, string) (dataaccess.LoginResult, error) {
			return dataaccess.LoginResult{}, errors.New("unexpected refresh")
		},
		loginWithAPIKey: func(context.Context, string) (dataaccess.LoginResult, error) {
			return dataaccess.LoginResult{}, errors.New("unexpected api key login")
		},
		now: func() time.Time { return testNow },
	}
}

func TestStatusCommandStructure(t *testing.T) {
	require.Equal(t, "status [flags]", Cmd.Use)
	require.Equal(t, "Show the current authentication status", Cmd.Short)
	require.NotEmpty(t, Cmd.Long)
	require.Contains(t, Cmd.Example, "omnistrate-ctl auth status")
	require.NotNil(t, Cmd.RunE)
	require.True(t, Cmd.SilenceUsage)
}

func TestGetStatusValidStoredToken(t *testing.T) {
	validToken := makeToken(testNow.Add(time.Hour))
	d := baseDeps()
	d.lookupAuthConfig = func() (config.AuthConfig, error) {
		return config.AuthConfig{Token: validToken, RefreshToken: "rt"}, nil
	}
	var seenToken string
	d.describeUser = func(_ context.Context, token string) (*openapiclient.DescribeUserResult, error) {
		seenToken = token
		return testUser(), nil
	}

	status := getStatus(context.Background(), d)

	require.True(t, status.LoggedIn)
	require.Equal(t, AuthMethodConfigFile, status.AuthMethod)
	require.Equal(t, validToken, seenToken)
	require.Equal(t, "user@example.com", status.Email)
	require.Equal(t, "Test User", status.Name)
	require.Equal(t, "user-123", status.UserID)
	require.Equal(t, "Example Org", status.OrgName)
	require.Equal(t, "org-123", status.OrgID)
	require.Equal(t, "root", status.Role)
	require.Equal(t, "Pro", status.Plan)
	require.True(t, status.RefreshTokenStored)
	require.Equal(t, testNow.Add(time.Hour).Format(time.RFC3339), status.TokenExpiresAt)
	require.Empty(t, status.Message)
}

func TestGetStatusExpiredTokenIsRefreshed(t *testing.T) {
	newToken := makeToken(testNow.Add(time.Hour))
	d := baseDeps()
	d.lookupAuthConfig = func() (config.AuthConfig, error) {
		return config.AuthConfig{Token: makeToken(testNow.Add(-time.Hour)), RefreshToken: "rt"}, nil
	}
	d.refreshToken = func(_ context.Context, rt string) (dataaccess.LoginResult, error) {
		require.Equal(t, "rt", rt)
		return dataaccess.LoginResult{JWTToken: newToken}, nil
	}
	var saved config.AuthConfig
	d.saveAuthConfig = func(ac config.AuthConfig) error {
		saved = ac
		return nil
	}

	status := getStatus(context.Background(), d)

	require.True(t, status.LoggedIn)
	require.Equal(t, AuthMethodConfigFile, status.AuthMethod)
	require.Equal(t, newToken, saved.Token)
	require.Equal(t, "rt", saved.RefreshToken, "the existing refresh token is kept when the server returns none")
}

func TestGetStatusNotLoggedIn(t *testing.T) {
	tests := []struct {
		name            string
		authConfig      config.AuthConfig
		lookupErr       error
		refreshErr      error
		describeErr     error
		expectedMessage string
	}{
		{
			name:            "no config file",
			lookupErr:       config.ErrConfigFileNotFound,
			expectedMessage: "no stored credentials",
		},
		{
			name:            "no auth config",
			lookupErr:       config.ErrAuthConfigNotFound,
			expectedMessage: "no stored credentials",
		},
		{
			name:            "expired token without refresh token",
			authConfig:      config.AuthConfig{Token: makeToken(testNow.Add(-time.Hour))},
			expectedMessage: "no refresh token is stored",
		},
		{
			name:            "malformed token without refresh token",
			authConfig:      config.AuthConfig{Token: "garbage"},
			expectedMessage: "no refresh token is stored",
		},
		{
			name:            "refresh fails",
			authConfig:      config.AuthConfig{Token: makeToken(testNow.Add(-time.Hour)), RefreshToken: "rt"},
			refreshErr:      errors.New("refresh token revoked"),
			expectedMessage: "refresh token revoked",
		},
		{
			name:            "server rejects token",
			authConfig:      config.AuthConfig{Token: makeToken(testNow.Add(time.Hour))},
			describeErr:     errors.New("unauthorized"),
			expectedMessage: "could not be verified: unauthorized",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := baseDeps()
			d.lookupAuthConfig = func() (config.AuthConfig, error) { return tt.authConfig, tt.lookupErr }
			if tt.refreshErr != nil {
				d.refreshToken = func(context.Context, string) (dataaccess.LoginResult, error) {
					return dataaccess.LoginResult{}, tt.refreshErr
				}
			}
			if tt.describeErr != nil {
				d.describeUser = func(context.Context, string) (*openapiclient.DescribeUserResult, error) {
					return nil, tt.describeErr
				}
			}

			status := getStatus(context.Background(), d)

			require.False(t, status.LoggedIn)
			require.Equal(t, AuthMethodNone, status.AuthMethod)
			require.Contains(t, status.Message, tt.expectedMessage)
			require.Empty(t, status.Email)
		})
	}
}

func TestGetStatusAPIKeyEnv(t *testing.T) {
	exchanged := makeToken(testNow.Add(time.Hour))
	d := baseDeps()
	d.apiKey = func() string { return "om_key" }
	d.loginWithAPIKey = func(_ context.Context, key string) (dataaccess.LoginResult, error) {
		require.Equal(t, "om_key", key)
		return dataaccess.LoginResult{JWTToken: exchanged, RefreshToken: "rt"}, nil
	}
	d.saveAuthConfig = func(config.AuthConfig) error {
		t.Fatal("the API key exchange must not save credentials")
		return nil
	}

	status := getStatus(context.Background(), d)

	require.True(t, status.LoggedIn)
	require.Equal(t, AuthMethodAPIKeyEnv, status.AuthMethod)
	require.Equal(t, "user@example.com", status.Email)
	require.False(t, status.RefreshTokenStored)
}

func TestGetStatusAPIKeyEnvExchangeFails(t *testing.T) {
	d := baseDeps()
	d.apiKey = func() string { return "om_key" }
	d.loginWithAPIKey = func(context.Context, string) (dataaccess.LoginResult, error) {
		return dataaccess.LoginResult{}, errors.New("invalid key")
	}

	status := getStatus(context.Background(), d)

	require.False(t, status.LoggedIn)
	require.Equal(t, AuthMethodNone, status.AuthMethod)
	require.Contains(t, status.Message, "invalid key")
}

func TestGetStatusStoredCredentialsTakePrecedenceOverAPIKey(t *testing.T) {
	d := baseDeps()
	d.lookupAuthConfig = func() (config.AuthConfig, error) {
		return config.AuthConfig{Token: makeToken(testNow.Add(time.Hour))}, nil
	}
	d.apiKey = func() string { return "om_key" }

	status := getStatus(context.Background(), d)

	require.True(t, status.LoggedIn)
	require.Equal(t, AuthMethodConfigFile, status.AuthMethod)
}
