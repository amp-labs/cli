package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amp-labs/cli/request"
	"sigs.k8s.io/yaml"
)

var (
	errProviderArgRequired         = errors.New("give the provider as an argument, or use --file")
	errClientIdRequired            = errors.New("--client-id is required unless --file is used")
	errFileWithFlags               = errors.New("--file cannot be used with a provider argument, --client-id or --scope")
	errProviderAppFileMissingField = errors.New("the provider app file is missing a required field")
	errProviderAppFileTwoSecrets   = errors.New("the provider app file sets both clientSecret and clientSecretEnv")
	errClientSecretEnvUnset        = errors.New("the environment variable named by clientSecretEnv is unset or empty")
)

// providerAppFile is the YAML or JSON file that 'amp create:provider-app --file' reads. Its fields
// are the API's provider app fields, plus clientSecretEnv: the name of an environment variable that
// holds the client secret, so that the file itself can be kept free of secrets.
type providerAppFile struct {
	Provider        string                       `json:"provider"`
	ClientId        string                       `json:"clientId"`
	ClientSecret    string                       `json:"clientSecret,omitempty"`
	ClientSecretEnv string                       `json:"clientSecretEnv,omitempty"`
	Scopes          []string                     `json:"scopes,omitempty"`
	ExternalRef     string                       `json:"externalRef,omitempty"`
	Metadata        *request.ProviderAppMetadata `json:"metadata,omitempty"`
}

// providerAppParams builds the request from the file at filePath when one is given, and otherwise
// from the provider argument and the --client-id and --scope flags. ClientSecret is empty in the
// result when no secret was given this way; the caller then reads it from stdin or a prompt.
func providerAppParams(
	args []string, filePath, clientId string, scopes []string, lookupEnv func(string) (string, bool),
) (*request.CreateProviderAppParams, error) {
	if filePath == "" {
		if len(args) != 1 {
			return nil, errProviderArgRequired
		}

		if clientId == "" {
			return nil, errClientIdRequired
		}

		return &request.CreateProviderAppParams{Provider: args[0], ClientId: clientId, Scopes: scopes}, nil
	}

	if len(args) > 0 || clientId != "" || len(scopes) > 0 {
		return nil, errFileWithFlags
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read the provider app file: %w", err)
	}

	return parseProviderAppFile(data, lookupEnv)
}

// parseProviderAppFile turns a provider app file's contents into the request to send. A field the
// file format does not have is an error, so that a misspelled field is reported instead of dropped.
func parseProviderAppFile(
	data []byte, lookupEnv func(string) (string, bool),
) (*request.CreateProviderAppParams, error) {
	var file providerAppFile

	// sigs.k8s.io/yaml reads JSON too, since JSON is valid YAML.
	err := yaml.UnmarshalStrict(data, &file)
	if err != nil {
		return nil, fmt.Errorf("parse the provider app file: %w", err)
	}

	if file.Provider == "" {
		return nil, fmt.Errorf("%w: provider", errProviderAppFileMissingField)
	}

	if file.ClientId == "" {
		return nil, fmt.Errorf("%w: clientId", errProviderAppFileMissingField)
	}

	secret := file.ClientSecret

	if file.ClientSecretEnv != "" {
		if secret != "" {
			return nil, errProviderAppFileTwoSecrets
		}

		value, ok := lookupEnv(file.ClientSecretEnv)
		if !ok || value == "" {
			return nil, fmt.Errorf("%w: %s", errClientSecretEnvUnset, file.ClientSecretEnv)
		}

		secret = value
	}

	if secret != "" {
		// The same checks as a secret read from stdin, which also drop one trailing newline.
		secret, err = readClientSecret(strings.NewReader(secret))
		if err != nil {
			return nil, err
		}
	}

	return &request.CreateProviderAppParams{
		Provider:     file.Provider,
		ClientId:     file.ClientId,
		ClientSecret: secret,
		Scopes:       file.Scopes,
		ExternalRef:  file.ExternalRef,
		Metadata:     file.Metadata,
	}, nil
}
