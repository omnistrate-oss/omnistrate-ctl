package auth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuthCommands(t *testing.T) {
	require.Equal(t, "auth [operation] [flags]", Cmd.Use)
	require.Equal(t, "Inspect authentication state", Cmd.Short)
	require.NotEmpty(t, Cmd.Long)

	names := make([]string, 0)
	for _, c := range Cmd.Commands() {
		names = append(names, c.Name())
	}
	require.Contains(t, names, "status")
}
