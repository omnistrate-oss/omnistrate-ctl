package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
)

func TestGetLogLevel(t *testing.T) {
	logLevel := GetLogLevel()
	assert.Equal(t, "info", logLevel)
}

func TestGetLogLevelCustom(t *testing.T) {
	t.Setenv(logLevel, "debug")
	logLevel := GetLogLevel()
	assert.Equal(t, "debug", logLevel)
}

func TestGetLogFormat(t *testing.T) {
	logFormat := GetLogFormat()
	assert.Equal(t, "pretty", logFormat)
}

func TestGetLogFormatCustom(t *testing.T) {
	t.Setenv(logFormat, "json")
	logFormat := GetLogFormat()
	assert.Equal(t, "json", logFormat)
}

func TestGetHost(t *testing.T) {
	host := GetHost()
	assert.Equal(t, "api.omnistrate.cloud", host)
}

func TestGetHostCustom(t *testing.T) {
	t.Setenv(omnistrateHost, "example.com")
	host := GetHost()
	assert.Equal(t, "example.com", host)
}

func TestGetRootDomain(t *testing.T) {
	rootDomain := GetRootDomain()
	assert.Equal(t, "omnistrate.cloud", rootDomain)
}

func TestGetRootDomainCustom(t *testing.T) {
	t.Setenv(omnistrateRootDomain, "example.com")
	rootDomain := GetRootDomain()
	assert.Equal(t, "example.com", rootDomain)
}

func TestGetHostScheme(t *testing.T) {
	hostScheme := GetHostScheme()
	assert.Equal(t, "https", hostScheme)
}

func TestGetHostSchemeCustom(t *testing.T) {
	t.Setenv(omnistrateHostSchema, "http")
	hostScheme := GetHostScheme()
	assert.Equal(t, "http", hostScheme)
}

func TestGetDebug(t *testing.T) {
	debug := IsDebugLogLevel()
	assert.False(t, debug)
}

func TestGetDebugTrue(t *testing.T) {
	t.Setenv(logLevel, "debug")
	debug := IsDebugLogLevel()
	assert.True(t, debug)
}

func TestGetClientTimeout(t *testing.T) {
	clientTimeout := GetClientTimeout()
	assert.Equal(t, time.Duration(300000000000), clientTimeout)
}

func TestGetClientTimeoutOverride(t *testing.T) {
	t.Setenv(clientTimeoutOld, "1")
	clientTimeout := GetClientTimeout()
	assert.Equal(t, time.Duration(1)*time.Second, clientTimeout)
}

func TestGetClientTimeoutNewEnvVar(t *testing.T) {
	t.Setenv(clientTimeout, "10")
	clientTimeout := GetClientTimeout()
	assert.Equal(t, time.Duration(10)*time.Second, clientTimeout)
}

func TestGetClientTimeoutNewEnvVarTakesPrecedence(t *testing.T) {
	t.Setenv(clientTimeoutOld, "1")
	t.Setenv(clientTimeout, "10")
	clientTimeout := GetClientTimeout()
	assert.Equal(t, time.Duration(10)*time.Second, clientTimeout)
}

func TestDryRun(t *testing.T) {
	t.Setenv(dryRunEnv, "true")
	assert.True(t, IsDryRun(), "DryRun should be true for tests")
}

func TestDryRunModify(t *testing.T) {
	t.Setenv(dryRunEnv, "false")
	assert.False(t, IsDryRun(), "DryRun should be false")
	t.Setenv(dryRunEnv, "true")
	assert.True(t, IsDryRun(), "DryRun should be true")
}
func TestGetLlmsTxtURL(t *testing.T) {
	url := GetLlmsTxtURL()
	assert.Equal(t, "https://docs.omnistrate.com/llms.txt", url)
}

func TestGetLlmsTxtURLCustom(t *testing.T) {
	t.Setenv(omnistrateDocsDomain, "custom.example.com")
	url := GetLlmsTxtURL()
	assert.Equal(t, "https://custom.example.com/llms.txt", url)
}

func TestGetComposeSpecUrls(t *testing.T) {
	urls := GetComposeSpecUrls()
	// The reference lives under build-guides; spec-guides is the previous location
	// kept as a fallback.
	assert.Equal(t, []string{
		"https://docs.omnistrate.com/build-guides/compose-spec/index.md",
		"https://docs.omnistrate.com/spec-guides/compose-spec/index.md",
	}, urls)
	assert.Equal(t, urls[0], GetComposeSpecUrl())
}

func TestGetPlanSpecUrls(t *testing.T) {
	urls := GetPlanSpecUrls()
	assert.Equal(t, []string{
		"https://docs.omnistrate.com/spec-guides/plan-spec/index.md",
		"https://docs.omnistrate.com/build-guides/plan-spec/index.md",
	}, urls)
	assert.Equal(t, urls[0], GetPlanSpecUrl())
}

func TestSpecUrlsHonourCustomDocsDomain(t *testing.T) {
	t.Setenv(omnistrateDocsDomain, "custom.example.com")
	for _, url := range append(GetComposeSpecUrls(), GetPlanSpecUrls()...) {
		assert.Contains(t, url, "https://custom.example.com/")
	}
}

func makeJWT(exp int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	payload, _ := json.Marshal(map[string]interface{}{"exp": exp})
	claims := base64.RawURLEncoding.EncodeToString(payload)
	return fmt.Sprintf("%s.%s.fakesig", header, claims)
}

func TestIsTokenExpired_ValidToken(t *testing.T) {
	token := makeJWT(time.Now().Add(1 * time.Hour).Unix())
	assert.False(t, IsTokenExpired(token, 30*time.Second))
}

func TestIsTokenExpired_ExpiredToken(t *testing.T) {
	token := makeJWT(time.Now().Add(-1 * time.Hour).Unix())
	assert.True(t, IsTokenExpired(token, 0))
}

func TestIsTokenExpired_WithinMargin(t *testing.T) {
	token := makeJWT(time.Now().Add(10 * time.Second).Unix())
	assert.True(t, IsTokenExpired(token, 30*time.Second))
}

func TestIsTokenExpired_MalformedToken(t *testing.T) {
	assert.True(t, IsTokenExpired("not-a-jwt", 0))
	assert.True(t, IsTokenExpired("a.b", 0))
	assert.True(t, IsTokenExpired("", 0))
}

func TestIsTokenExpired_InvalidPayload(t *testing.T) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`not json`))
	token := fmt.Sprintf("%s.%s.sig", header, payload)
	assert.True(t, IsTokenExpired(token, 0))
}

func TestIsTokenExpired_ZeroExp(t *testing.T) {
	token := makeJWT(0)
	assert.True(t, IsTokenExpired(token, 0))
}

func TestGetRetryWaitMin(t *testing.T) {
	d := GetRetryWaitMin()
	assert.Equal(t, 5*time.Second, d)
}

func TestGetRetryWaitMinCustom(t *testing.T) {
	t.Setenv(retryWaitMin, "5")
	d := GetRetryWaitMin()
	assert.Equal(t, 5*time.Second, d)
}

func TestGetRetryWaitMax(t *testing.T) {
	d := GetRetryWaitMax()
	assert.Equal(t, 30*time.Second, d)
}

func TestGetRetryWaitMaxCustom(t *testing.T) {
	t.Setenv(retryWaitMax, "60")
	d := GetRetryWaitMax()
	assert.Equal(t, 60*time.Second, d)
}

func TestGetRetryMax(t *testing.T) {
	n := GetRetryMax()
	assert.Equal(t, 5, n)
}

func TestGetRetryMaxCustom(t *testing.T) {
	t.Setenv(retryMax, "10")
	n := GetRetryMax()
	assert.Equal(t, 10, n)
}

func TestCleanupArgsAndFlags_StringArray(t *testing.T) {
	cmd := &cobra.Command{Use: "test", RunE: func(cmd *cobra.Command, args []string) error { return nil }}
	cmd.Flags().StringArray("platforms", []string{"linux/amd64"}, "platforms")
	cmd.Flags().String("name", "default", "a string flag")

	// Simulate first execution modifying the flag
	_ = cmd.Flags().Set("platforms", "linux/arm64")
	val, _ := cmd.Flags().GetStringArray("platforms")
	assert.Equal(t, []string{"linux/arm64"}, val)

	// Cleanup should reset to default
	args := []string{}
	CleanupArgsAndFlags(cmd, &args)

	val, _ = cmd.Flags().GetStringArray("platforms")
	assert.Equal(t, []string{"linux/amd64"}, val)

	// Second cleanup should still return the same default (no bracket corruption)
	CleanupArgsAndFlags(cmd, &args)
	val, _ = cmd.Flags().GetStringArray("platforms")
	assert.Equal(t, []string{"linux/amd64"}, val)

	// String flags should also reset correctly
	name, _ := cmd.Flags().GetString("name")
	assert.Equal(t, "default", name)
}

func TestCleanupArgsAndFlags_EmptyStringArray(t *testing.T) {
	cmd := &cobra.Command{Use: "test", RunE: func(cmd *cobra.Command, args []string) error { return nil }}
	cmd.Flags().StringArray("tags", []string{}, "tags")

	_ = cmd.Flags().Set("tags", "foo")
	val, _ := cmd.Flags().GetStringArray("tags")
	assert.Equal(t, []string{"foo"}, val)

	args := []string{}
	CleanupArgsAndFlags(cmd, &args)

	val, _ = cmd.Flags().GetStringArray("tags")
	assert.Equal(t, []string{}, val)
}

func TestCleanupArgsAndFlags_ResetsChanged(t *testing.T) {
	cmd := &cobra.Command{Use: "test", RunE: func(cmd *cobra.Command, args []string) error { return nil }}
	cmd.Flags().String("tags", "", "tags")
	cmd.Flags().StringArray("platforms", []string{}, "platforms")

	// Simulate first execution setting a flag
	_ = cmd.Flags().Set("tags", "env=prod")
	assert.True(t, cmd.Flags().Changed("tags"))

	args := []string{}
	CleanupArgsAndFlags(cmd, &args)

	// Subsequent in-process executions must see a pristine flag set: flags that
	// were never passed must not read as Changed just because cleanup reset them
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		assert.False(t, f.Changed, "flag %s should not be marked Changed after cleanup", f.Name)
	})
}

func TestTokenExpiry(t *testing.T) {
	exp := time.Now().Add(time.Hour).Truncate(time.Second)
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, exp.Unix())))

	got, ok := TokenExpiry("h." + payload + ".s")
	assert.True(t, ok)
	assert.True(t, exp.Equal(got))

	_, ok = TokenExpiry("not-a-jwt")
	assert.False(t, ok)

	_, ok = TokenExpiry("h." + base64.RawURLEncoding.EncodeToString([]byte(`{}`)) + ".s")
	assert.False(t, ok)
}
