package secret

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/omnistrate-oss/omnistrate-ctl/cmd/common"
	"github.com/omnistrate-oss/omnistrate-ctl/cmd/environment"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/config"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/dataaccess"
	"github.com/omnistrate-oss/omnistrate-ctl/internal/utils"
	"github.com/spf13/cobra"
)

const (
	// #nosec G101 -- This is just an example string for CLI help, not actual credentials
	secretSetExample = `# Set a secret for dev environment
omnistrate-ctl secret set dev my-secret my-value

# Set a secret for prod environment
omnistrate-ctl secret set prod db-password secret123

# Read the value from a file (keeps it out of shell history and process listings)
omnistrate-ctl secret set dev backup-key --value-file ./key.pem

# Read the value from stdin
cat ./key.pem | omnistrate-ctl secret set dev backup-key --value-stdin`
)

var secretSetCmd = &cobra.Command{
	Use:          "set [environment-type] [secret-name] [secret-value] [flags]",
	Short:        "Set an environment secret",
	Long:         `This command helps you create or update a secret for a specific environment type.`,
	Example:      secretSetExample,
	RunE:         runSecretSet,
	SilenceUsage: true,
}

func init() {
	secretSetCmd.Args = cobra.RangeArgs(2, 3)
	secretSetCmd.Flags().String("value-file", "", "Read the secret value from this file instead of the command line")
	secretSetCmd.Flags().Bool("value-stdin", false, "Read the secret value from stdin instead of the command line")
}

// resolveSecretValue returns the secret value from exactly one source: the third argument,
// --value-file or --value-stdin. One trailing newline is removed from file and stdin input.
func resolveSecretValue(args []string, valueFile string, valueStdin bool, stdin io.Reader) (string, error) {
	sources := 0
	if len(args) > 2 {
		sources++
	}
	if valueFile != "" {
		sources++
	}
	if valueStdin {
		sources++
	}
	if sources == 0 {
		return "", errors.New("a secret value is required: pass it as an argument, or use --value-file or --value-stdin")
	}
	if sources > 1 {
		return "", errors.New("provide the secret value in only one way: argument, --value-file or --value-stdin")
	}

	var raw string
	switch {
	case len(args) > 2:
		return args[2], nil
	case valueFile != "":
		data, err := os.ReadFile(valueFile)
		if err != nil {
			return "", fmt.Errorf("failed to read --value-file: %w", err)
		}
		raw = string(data)
	default:
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("failed to read the secret value from stdin: %w", err)
		}
		raw = string(data)
	}

	raw = strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
	if raw == "" {
		return "", errors.New("the secret value is empty")
	}
	return raw, nil
}

func runSecretSet(cmd *cobra.Command, args []string) error {
	defer config.CleanupArgsAndFlags(cmd, &args)

	environmentType := args[0]
	secretName := args[1]

	valueFile, err := cmd.Flags().GetString("value-file")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	valueStdin, err := cmd.Flags().GetBool("value-stdin")
	if err != nil {
		utils.PrintError(err)
		return err
	}
	secretValue, err := resolveSecretValue(args, valueFile, valueStdin, cmd.InOrStdin())
	if err != nil {
		utils.PrintError(err)
		return err
	}

	// Validate environment type
	if err := environment.ValidateEnvironmentType(environmentType); err != nil {
		utils.PrintError(err)
		return err
	}

	// Validate user login
	token, err := common.GetTokenWithLogin()
	if err != nil {
		utils.PrintError(err)
		return err
	}

	// Set the secret
	err = dataaccess.SetSecret(cmd.Context(), token, environmentType, secretName, secretValue)
	if err != nil {
		utils.PrintError(err)
		return err
	}

	fmt.Printf("Successfully set secret '%s' for environment type '%s'\n", secretName, environmentType)
	return nil
}
