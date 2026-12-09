package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amp-labs/cli/clerk"
	"github.com/amp-labs/cli/flags"
	"github.com/amp-labs/cli/logger"
	"github.com/amp-labs/cli/request"
	"github.com/spf13/cobra"
)

var (
	errNoProviderApp    = errors.New("the project has no provider app for this provider")
	errManyProviderApps = errors.New("the project has more than one provider app for this provider")
)

type providerAppUpdater interface {
	ListProviderApps(ctx context.Context) ([]*request.ProviderApp, error)
	UpdateProviderApp(
		ctx context.Context, providerAppId string, params *request.UpdateProviderAppParams,
	) (*request.ProviderApp, error)
}

type providerAppUpdaterFactory func(projectId string, apiKey string) providerAppUpdater

// The provider app fields that an update can name.
const (
	providerAppFieldClientId     = "clientId"
	providerAppFieldClientSecret = "clientSecret"
	providerAppFieldScopes       = "scopes"
	providerAppFieldExternalRef  = "externalRef"
	providerAppFieldMetadata     = "metadata"
)

// providerAppUpdate turns what a provider app file gives into an update. The API changes exactly
// the fields that the update names, so a field the file leaves out keeps its current value. The
// provider says which app to update, so it is never changed.
func providerAppUpdate(params *request.CreateProviderAppParams) *request.UpdateProviderAppParams {
	update := &request.UpdateProviderAppParams{ProviderApp: map[string]any{}}

	set := func(field string, value any) {
		update.UpdateMask = append(update.UpdateMask, field)
		update.ProviderApp[field] = value
	}

	set(providerAppFieldClientId, params.ClientId)

	if params.ClientSecret != "" {
		set(providerAppFieldClientSecret, params.ClientSecret)
	}

	// "scopes: []" gives an empty, non-nil list, which removes every scope.
	if params.Scopes != nil {
		set(providerAppFieldScopes, params.Scopes)
	}

	// The API ignores an empty externalRef, so there is no way to clear it.
	if params.ExternalRef != "" {
		set(providerAppFieldExternalRef, params.ExternalRef)
	}

	if params.Metadata != nil {
		set(providerAppFieldMetadata, params.Metadata)
	}

	return update
}

// findProviderApp returns the project's provider app for provider. A project has at most one.
func findProviderApp(apps []*request.ProviderApp, provider string) (*request.ProviderApp, error) {
	var found *request.ProviderApp

	for _, app := range apps {
		if app.Provider != provider {
			continue
		}

		if found != nil {
			return nil, fmt.Errorf("%w: %s", errManyProviderApps, provider)
		}

		found = app
	}

	if found == nil {
		return nil, fmt.Errorf("%w: %s (create it with 'amp create:provider-app')", errNoProviderApp, provider)
	}

	return found, nil
}

// updateProviderApp finds the project's provider app for the file's provider and updates it. It
// returns the updated app and the fields that the update changed.
func updateProviderApp(
	ctx context.Context, client providerAppUpdater, params *request.CreateProviderAppParams,
) (*request.ProviderApp, []string, error) {
	apps, err := client.ListProviderApps(ctx)
	if err != nil {
		return nil, nil, err
	}

	app, err := findProviderApp(apps, params.Provider)
	if err != nil {
		return nil, nil, err
	}

	update := providerAppUpdate(params)

	updated, err := client.UpdateProviderApp(ctx, app.Id, update)
	if err != nil {
		return nil, nil, err
	}

	return updated, update.UpdateMask, nil
}

func newUpdateProviderAppCmd(newClient providerAppUpdaterFactory, getProjectId projectIdResolver) *cobra.Command {
	var (
		filePath          string
		clientSecretStdin bool
	)

	cmd := &cobra.Command{
		Use:   "update:provider-app --file <file>",
		Short: "Update a provider app from a file",
		Long: `Update a project's provider app to match a YAML or JSON file, in the format that
'amp create:provider-app --file' reads. The provider in the file says which app to update.

Only the fields the file gives change; a field it leaves out keeps its current value.
"scopes: []" removes every scope. An externalRef cannot be cleared, only replaced.

The client secret changes only when the file gives one (clientSecret or clientSecretEnv), or
when --client-secret-stdin is used. A file without a secret can therefore be run again and
again without asking for one.`,
		Example: `  amp update:provider-app --file salesforce-app.yaml -p my-project
  amp update:provider-app --file salesforce-app.yaml --client-secret-stdin -p my-project < new-secret.txt`,
		Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			projectId := getProjectId()
			apiKey := flags.GetAPIKey()

			if flags.GetDebugMode() {
				logger.Fatal("Debug logging is not available when submitting a client secret")
			}

			params, err := providerAppParams(nil, filePath, "", nil, os.LookupEnv)
			if err != nil {
				logger.FatalErr("Unable to read the provider app", err)
			}

			if clientSecretStdin {
				if params.ClientSecret != "" {
					logger.Fatal("The file already gives the client secret, so --client-secret-stdin cannot be used")
				}

				params.ClientSecret, err = readClientSecret(cmd.InOrStdin())
				if err != nil {
					logger.FatalErr("Unable to read client secret", err)
				}
			}

			app, fields, err := updateProviderApp(cmd.Context(), newClient(projectId, apiKey), params)
			if err != nil {
				if errors.Is(err, clerk.ErrNoSessions) {
					logger.Fatal("Authenticated session has expired, please log in using amp login")
				} else {
					logger.FatalErr("Unable to update provider app", err)
				}
			}

			logger.Infof("Provider App ID: %s, Provider: %s, Updated: %s",
				app.Id, app.Provider, strings.Join(fields, ", "))
		},
	}

	cmd.Flags().StringVar(&filePath, "file", "", "The YAML or JSON file that the provider app should match")
	cmd.Flags().BoolVar(&clientSecretStdin, "client-secret-stdin", false,
		"Read a new OAuth client secret from stdin")

	err := cmd.MarkFlagRequired("file")
	if err != nil {
		logger.FatalErr("unable to require file flag", err)
	}

	return cmd
}

var updateProviderAppCmd = newUpdateProviderAppCmd( //nolint:gochecknoglobals
	func(projectId string, apiKey string) providerAppUpdater {
		return request.NewAPIClient(projectId, &apiKey)
	},
	flags.GetProjectOrFail,
)

func init() {
	rootCmd.AddCommand(updateProviderAppCmd)
}
