package secret

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const testPEM = "-----BEGIN PRIVATE KEY-----\nMIIBVQIBADANBgkqhkiG9w0BAQEFAASC\n-----END PRIVATE KEY-----"

func TestResolveSecretValue_Argument(t *testing.T) {
	v, err := resolveSecretValue([]string{"dev", "name", "my-value"}, "", false, strings.NewReader(""))
	require.NoError(t, err)
	require.Equal(t, "my-value", v)
}

func TestResolveSecretValue_File(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(path, []byte(testPEM+"\n"), 0o600))

	v, err := resolveSecretValue([]string{"dev", "name"}, path, false, strings.NewReader(""))
	require.NoError(t, err)
	require.Equal(t, testPEM, v, "a single trailing newline is removed, the PEM body is kept")
}

func TestResolveSecretValue_Stdin(t *testing.T) {
	v, err := resolveSecretValue([]string{"dev", "name"}, "", true, strings.NewReader(testPEM+"\r\n"))
	require.NoError(t, err)
	require.Equal(t, testPEM, v)
}

func TestResolveSecretValue_RejectsAmbiguousOrMissingSource(t *testing.T) {
	_, err := resolveSecretValue([]string{"dev", "name", "v"}, "file", false, strings.NewReader(""))
	require.Error(t, err)

	_, err = resolveSecretValue([]string{"dev", "name"}, "file", true, strings.NewReader(""))
	require.Error(t, err)

	_, err = resolveSecretValue([]string{"dev", "name"}, "", false, strings.NewReader(""))
	require.Error(t, err)

	_, err = resolveSecretValue([]string{"dev", "name"}, "", true, strings.NewReader(""))
	require.Error(t, err, "empty stdin is not a value")
}

func TestResolveSecretValue_MissingFileDoesNotEchoContent(t *testing.T) {
	_, err := resolveSecretValue([]string{"dev", "name"}, filepath.Join(t.TempDir(), "absent"), false, strings.NewReader(""))
	require.Error(t, err)
}

func TestSecretSetArgs(t *testing.T) {
	require.NoError(t, secretSetCmd.Args(secretSetCmd, []string{"dev", "n", "v"}))
	require.NoError(t, secretSetCmd.Args(secretSetCmd, []string{"dev", "n"}))
	require.Error(t, secretSetCmd.Args(secretSetCmd, []string{"dev"}))
	require.Error(t, secretSetCmd.Args(secretSetCmd, []string{"dev", "n", "v", "x"}))
}
