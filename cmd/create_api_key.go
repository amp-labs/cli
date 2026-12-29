package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/amp-labs/cli/clerk"
	"github.com/amp-labs/cli/flags"
	"github.com/amp-labs/cli/logger"
	"github.com/amp-labs/cli/request"
	"github.com/amp-labs/cli/utils"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const (
	apiKeyScopeFull     = "full"
	apiKeyScopeFrontend = "frontend"
)

var errInvalidAPIKeyScope = errors.New("invalid scope")

type apiKeyCreator interface {
	CreateApiKey(ctx context.Context, params *request.CreateApiKeyParams) (*request.ApiKey, error)
}

// createAPIKey checks the scope, creates the key and writes it to out in the given format.
func createAPIKey(
	ctx context.Context, client apiKeyCreator, label, scope string, format utils.Format, out io.Writer,
) error {
	if !slices.Contains([]string{apiKeyScopeFull, apiKeyScopeFrontend}, scope) {
		return fmt.Errorf("%w %q: use %q or %q", errInvalidAPIKeyScope, scope, apiKeyScopeFull, apiKeyScopeFrontend)
	}

	key, err := client.CreateApiKey(ctx, &request.CreateApiKeyParams{
		Label:  label,
		Scopes: []string{scope},
	})
	if err != nil {
		return err
	}

	return utils.WriteStruct(out, format, key)
}

var createAPIKeyCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:   "create:api-key <label>",
	Short: "Create an API key for a project",
	Long: `Create an API key for the project given by --project, and print it as JSON or YAML.

A key with the "full" scope (the default) can call every API operation. A key with the
"frontend" scope can call only what Ampersand's UI components need. For UI components in
production, Ampersand recommends JWT authentication instead of any API key.

The key is a secret: save it as soon as it is printed.`,
	Example: `  amp create:api-key ci-deploys --project my-project
  amp create:api-key web-app --scope frontend --project my-project --format yaml`,
	Args: cobra.ExactArgs(1),
	// Every command that offers --format binds the same viper key, so the last command to bind it
	// in init() would otherwise decide which --format flag is read. Bind this command's flag when it runs.
	PreRunE: func(cmd *cobra.Command, _ []string) error {
		return viper.BindPFlag("format", cmd.Flags().Lookup("format"))
	},
	Run: func(cmd *cobra.Command, args []string) {
		projectId := flags.GetProjectOrFail()
		apiKey := flags.GetAPIKey()
		scope, _ := cmd.Flags().GetString("scope")

		format := flags.GetOutputFormat()
		if format == utils.Unknown {
			logger.Fatal("Unknown output format, use json or yaml")
		}

		client := request.NewAPIClient(projectId, &apiKey)

		err := createAPIKey(cmd.Context(), client, args[0], scope, format, os.Stdout)
		if err != nil {
			if errors.Is(err, clerk.ErrNoSessions) {
				logger.FatalErr("Authenticated session has expired, please log in using amp login", err)
			} else {
				logger.FatalErr("Unable to create API key", err)
			}
		}
	},
}

func init() {
	err := flags.InitAndBindFormatFlag(createAPIKeyCmd)
	if err != nil {
		logger.FatalErr("unable to initialize flags", err)
	}

	createAPIKeyCmd.Flags().String("scope", apiKeyScopeFull,
		fmt.Sprintf("What the key can call: %q or %q", apiKeyScopeFull, apiKeyScopeFrontend))

	rootCmd.AddCommand(createAPIKeyCmd)
}
