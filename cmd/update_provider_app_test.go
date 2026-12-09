package cmd

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/amp-labs/cli/request"
)

const (
	testProviderAppId   = "provider-app-id"
	testFileFlag        = "--file"
	testSecretStdinFlag = "--client-secret-stdin"
)

type fakeProviderAppUpdater struct {
	apps        []*request.ProviderApp
	updatedId   string
	updatedWith *request.UpdateProviderAppParams
}

func (f *fakeProviderAppUpdater) ListProviderApps(context.Context) ([]*request.ProviderApp, error) {
	return f.apps, nil
}

func (f *fakeProviderAppUpdater) UpdateProviderApp(
	_ context.Context, providerAppId string, params *request.UpdateProviderAppParams,
) (*request.ProviderApp, error) {
	f.updatedId = providerAppId
	f.updatedWith = params

	return &request.ProviderApp{Id: providerAppId, Provider: testProviderAppProvider}, nil
}

func TestProviderAppUpdateNamesOnlyTheFieldsTheFileGives(t *testing.T) {
	t.Parallel()

	update := providerAppUpdate(&request.CreateProviderAppParams{
		Provider: testProviderAppProvider,
		ClientId: testProviderAppClientId,
	})

	if !slices.Equal(update.UpdateMask, []string{providerAppFieldClientId}) {
		t.Errorf("update mask = %v, want [clientId]", update.UpdateMask)
	}

	if _, ok := update.ProviderApp["provider"]; ok {
		t.Error("the update changes the provider, which says which app to update")
	}
}

func TestProviderAppUpdateNamesEveryFieldTheFileGives(t *testing.T) {
	t.Parallel()

	externalRef := "update-test"
	metadata := &request.ProviderAppMetadata{ProviderParams: map[string]string{"workspace": externalRef}}

	update := providerAppUpdate(&request.CreateProviderAppParams{
		Provider:     testProviderAppProvider,
		ClientId:     testProviderAppClientId,
		ClientSecret: testClientSecret,
		Scopes:       []string{testProviderAppReadScope},
		ExternalRef:  externalRef,
		Metadata:     metadata,
	})

	wantMask := []string{
		providerAppFieldClientId, providerAppFieldClientSecret, providerAppFieldScopes,
		providerAppFieldExternalRef, providerAppFieldMetadata,
	}
	if !slices.Equal(update.UpdateMask, wantMask) {
		t.Errorf("update mask = %v, want %v", update.UpdateMask, wantMask)
	}

	want := map[string]any{
		providerAppFieldClientId:     testProviderAppClientId,
		providerAppFieldClientSecret: testClientSecret,
		providerAppFieldScopes:       []string{testProviderAppReadScope},
		providerAppFieldExternalRef:  externalRef,
		providerAppFieldMetadata:     metadata,
	}
	if !reflect.DeepEqual(update.ProviderApp, want) {
		t.Errorf("update values = %#v, want %#v", update.ProviderApp, want)
	}
}

func TestProviderAppUpdateSendsAnEmptyScopeListToRemoveEveryScope(t *testing.T) {
	t.Parallel()

	update := providerAppUpdate(&request.CreateProviderAppParams{
		Provider: testProviderAppProvider,
		ClientId: testProviderAppClientId,
		Scopes:   []string{},
	})

	scopes, ok := update.ProviderApp[providerAppFieldScopes].([]string)
	if !slices.Contains(update.UpdateMask, providerAppFieldScopes) || !ok || scopes == nil || len(scopes) != 0 {
		t.Fatalf("update = %#v, want scopes named with an empty list", update)
	}
}

func TestFindProviderApp(t *testing.T) {
	t.Parallel()

	asana := &request.ProviderApp{Id: testProviderAppId, Provider: testProviderAppProvider}
	hubspot := &request.ProviderApp{Id: "other-id", Provider: "hubspot"}

	found, err := findProviderApp([]*request.ProviderApp{hubspot, asana}, testProviderAppProvider)
	if err != nil || found != asana {
		t.Errorf("findProviderApp = %v, %v, want the asana app", found, err)
	}

	_, err = findProviderApp([]*request.ProviderApp{hubspot}, testProviderAppProvider)
	if !errors.Is(err, errNoProviderApp) {
		t.Errorf("with no asana app: error = %v, want errNoProviderApp", err)
	}

	_, err = findProviderApp([]*request.ProviderApp{asana, asana}, testProviderAppProvider)
	if !errors.Is(err, errManyProviderApps) {
		t.Errorf("with two asana apps: error = %v, want errManyProviderApps", err)
	}
}

func runTestUpdateProviderAppCmd(client *fakeProviderAppUpdater, args []string, stdin string) error {
	cmd := newUpdateProviderAppCmd(func(string, string) providerAppUpdater {
		return client
	}, func() string {
		return testProject
	})
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)

	return cmd.Execute()
}

func TestUpdateProviderAppCommandUpdatesTheFilesProviderWithoutAskingForASecret(t *testing.T) {
	t.Parallel()

	path := writeProviderAppFile(t, "app.yaml",
		"provider: asana\nclientId: test-client-id\nscopes: [projects:read]\n")
	client := &fakeProviderAppUpdater{apps: []*request.ProviderApp{
		{Id: testProviderAppId, Provider: testProviderAppProvider},
	}}

	// Nothing on stdin: the command must not try to read a secret.
	err := runTestUpdateProviderAppCmd(client, []string{testFileFlag, path}, "")
	if err != nil {
		t.Fatalf("execute update provider app command: %v", err)
	}

	if client.updatedId != testProviderAppId {
		t.Errorf("updated app = %q, want %q", client.updatedId, testProviderAppId)
	}

	if !slices.Equal(client.updatedWith.UpdateMask, []string{providerAppFieldClientId, providerAppFieldScopes}) {
		t.Errorf("update mask = %v, want [clientId scopes]", client.updatedWith.UpdateMask)
	}
}

func TestUpdateProviderAppCommandReadsANewSecretFromStdin(t *testing.T) {
	t.Parallel()

	path := writeProviderAppFile(t, "app.yaml", "provider: asana\nclientId: test-client-id\n")
	client := &fakeProviderAppUpdater{apps: []*request.ProviderApp{
		{Id: testProviderAppId, Provider: testProviderAppProvider},
	}}

	err := runTestUpdateProviderAppCmd(client, []string{testFileFlag, path, testSecretStdinFlag}, testClientSecret+"\n")
	if err != nil {
		t.Fatalf("execute update provider app command: %v", err)
	}

	if client.updatedWith.ProviderApp[providerAppFieldClientSecret] != testClientSecret {
		t.Errorf("update = %#v, want the secret from stdin", client.updatedWith)
	}
}

func TestUpdateProviderAppCommandRequiresAFile(t *testing.T) {
	t.Parallel()

	// An empty slice, not nil: with nil, cobra reads the test binary's own arguments.
	err := runTestUpdateProviderAppCmd(&fakeProviderAppUpdater{}, []string{}, "")
	if err == nil || !strings.Contains(err.Error(), "file") {
		t.Fatalf("error = %v, want one saying --file is required", err)
	}
}
