package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/amp-labs/cli/request"
)

const testClientSecretEnv = "TEST_PROVIDER_APP_SECRET"

func noEnv(string) (string, bool) { return "", false }

func envWithSecret(name string) (string, bool) {
	if name == testClientSecretEnv {
		return testClientSecret + "\n", true
	}

	return "", false
}

func writeProviderAppFile(t *testing.T, name, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)

	err := os.WriteFile(path, []byte(contents), 0o600)
	if err != nil {
		t.Fatalf("write %s: %v", name, err)
	}

	return path
}

func TestParseProviderAppFileReadsEveryFieldFromYAML(t *testing.T) {
	t.Parallel()

	params, err := parseProviderAppFile([]byte(`
provider: asana
clientId: test-client-id
clientSecretEnv: TEST_PROVIDER_APP_SECRET
scopes: [projects:read, tasks:read]
externalRef: acme-asana
metadata:
  providerParams:
    workspace: acme
  authQueryParams:
    prompt: [consent]
`), envWithSecret)
	if err != nil {
		t.Fatalf("parseProviderAppFile: %v", err)
	}

	want := &request.CreateProviderAppParams{
		Provider:     testProviderAppProvider,
		ClientId:     testProviderAppClientId,
		ClientSecret: testClientSecret,
		Scopes:       []string{testProviderAppReadScope, "tasks:read"},
		ExternalRef:  "acme-asana",
		Metadata: &request.ProviderAppMetadata{
			ProviderParams:  map[string]string{"workspace": "acme"},
			AuthQueryParams: map[string][]string{"prompt": {"consent"}},
		},
	}
	if !reflect.DeepEqual(params, want) {
		t.Fatalf("params = %#v, want %#v", params, want)
	}
}

func TestParseProviderAppFileReadsJSONWithAnInlineSecret(t *testing.T) {
	t.Parallel()

	params, err := parseProviderAppFile([]byte(
		`{"provider": "asana", "clientId": "test-client-id", "clientSecret": "test-client-secret"}`), noEnv)
	if err != nil {
		t.Fatalf("parseProviderAppFile: %v", err)
	}

	if params.Provider != testProviderAppProvider || params.ClientSecret != testClientSecret {
		t.Fatalf("params = %#v, want provider asana and the inline secret", params)
	}
}

func TestParseProviderAppFileLeavesTheSecretEmptyWhenTheFileGivesNone(t *testing.T) {
	t.Parallel()

	params, err := parseProviderAppFile([]byte("provider: asana\nclientId: test-client-id\n"), noEnv)
	if err != nil {
		t.Fatalf("parseProviderAppFile: %v", err)
	}

	if params.ClientSecret != "" {
		t.Fatal("ClientSecret is set, want it empty so that the command asks for it")
	}
}

func TestParseProviderAppFileRejectsBadFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		contents string
		wantErr  error
	}{
		{"missing provider", "clientId: test-client-id\n", errProviderAppFileMissingField},
		{"missing client ID", "provider: asana\n", errProviderAppFileMissingField},
		{
			"secret and secret variable",
			"provider: asana\nclientId: id\nclientSecret: s\nclientSecretEnv: TEST_PROVIDER_APP_SECRET\n",
			errProviderAppFileTwoSecrets,
		},
		{"unset secret variable", "provider: asana\nclientId: id\nclientSecretEnv: NOT_SET\n", errClientSecretEnvUnset},
		{"multi-line secret", "provider: asana\nclientId: id\nclientSecret: \"a\\nb\"\n", errClientSecretMultiline},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseProviderAppFile([]byte(test.contents), envWithSecret)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestParseProviderAppFileRejectsAMisspelledField(t *testing.T) {
	t.Parallel()

	_, err := parseProviderAppFile([]byte("provider: asana\nclient_id: test-client-id\n"), noEnv)
	if err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Fatalf("error = %v, want one that names the unknown field client_id", err)
	}
}

func TestProviderAppParamsRejectsAFileWithFlags(t *testing.T) {
	t.Parallel()

	path := writeProviderAppFile(t, "app.yaml", "provider: asana\nclientId: test-client-id\n")

	for _, call := range []struct {
		args     []string
		clientId string
		scopes   []string
	}{
		{args: []string{testProviderAppProvider}},
		{clientId: testProviderAppClientId},
		{scopes: []string{testProviderAppReadScope}},
	} {
		_, err := providerAppParams(call.args, path, call.clientId, call.scopes, noEnv)
		if !errors.Is(err, errFileWithFlags) {
			t.Errorf("providerAppParams(%v, %q, %v) error = %v, want errFileWithFlags",
				call.args, call.clientId, call.scopes, err)
		}
	}
}

func TestProviderAppParamsNeedsTheProviderAndClientIdWithoutAFile(t *testing.T) {
	t.Parallel()

	_, err := providerAppParams(nil, "", testProviderAppClientId, nil, noEnv)
	if !errors.Is(err, errProviderArgRequired) {
		t.Errorf("without a provider: error = %v, want errProviderArgRequired", err)
	}

	_, err = providerAppParams([]string{testProviderAppProvider}, "", "", nil, noEnv)
	if !errors.Is(err, errClientIdRequired) {
		t.Errorf("without --client-id: error = %v, want errClientIdRequired", err)
	}
}

func TestCreateProviderAppCommandReadsAFileAndTheSecretFromStdin(t *testing.T) {
	t.Parallel()

	path := writeProviderAppFile(t, "app.json",
		`{"provider": "asana", "clientId": "test-client-id", "scopes": ["projects:read"], "externalRef": "acme"}`)

	client := &fakeProviderAppClient{}
	cmd := newCreateProviderAppCmd(func(_ string, _ string) providerAppClient {
		return client
	}, func() string {
		return testProject
	})
	cmd.SetIn(strings.NewReader(testClientSecret + "\n"))
	cmd.SetArgs([]string{testFileFlag, path, testSecretStdinFlag})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("execute create provider app command: %v", err)
	}

	got := client.createdWith
	if got == nil || got.Provider != testProviderAppProvider || got.ClientId != testProviderAppClientId ||
		got.ClientSecret != testClientSecret || got.ExternalRef != "acme" ||
		!slices.Equal(got.Scopes, []string{testProviderAppReadScope}) {
		t.Fatalf("create provider app params = %#v, want the file's fields and the secret from stdin", got)
	}
}
