package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/amp-labs/cli/request"
	"github.com/amp-labs/cli/utils"
)

const testAPIKeySecret = "new-secret"

type fakeAPIKeyCreator struct {
	got *request.CreateApiKeyParams
}

func (f *fakeAPIKeyCreator) CreateApiKey(
	_ context.Context, params *request.CreateApiKeyParams,
) (*request.ApiKey, error) {
	f.got = params

	return &request.ApiKey{
		Key:       testAPIKeySecret,
		Label:     params.Label,
		ProjectId: "project-id",
		Active:    true,
		Scopes:    params.Scopes,
	}, nil
}

func TestCreateAPIKeySendsTheScopeAndPrintsTheKeyAsJSON(t *testing.T) {
	t.Parallel()

	client := &fakeAPIKeyCreator{}

	var out bytes.Buffer

	err := createAPIKey(t.Context(), client, "web-app", apiKeyScopeFrontend, utils.JSON, &out)
	if err != nil {
		t.Fatalf("createAPIKey: %v", err)
	}

	if client.got.Label != "web-app" || !slices.Equal(client.got.Scopes, []string{apiKeyScopeFrontend}) {
		t.Errorf("request = %+v, want label web-app and scopes [frontend]", client.got)
	}

	var printed request.ApiKey

	err = json.Unmarshal(out.Bytes(), &printed)
	if err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}

	if printed.Key != testAPIKeySecret {
		t.Errorf("printed key = %q, want %q", printed.Key, testAPIKeySecret)
	}
}

func TestCreateAPIKeyPrintsYAML(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	err := createAPIKey(t.Context(), &fakeAPIKeyCreator{}, "ci", apiKeyScopeFull, utils.YAML, &out)
	if err != nil {
		t.Fatalf("createAPIKey: %v", err)
	}

	if !strings.Contains(out.String(), "key: "+testAPIKeySecret) {
		t.Errorf("YAML output does not hold the key:\n%s", out.String())
	}
}

func TestCreateAPIKeyRejectsAnUnknownScopeWithoutCallingTheAPI(t *testing.T) {
	t.Parallel()

	client := &fakeAPIKeyCreator{}

	var out bytes.Buffer

	err := createAPIKey(t.Context(), client, "ci", "admin", utils.JSON, &out)
	if !errors.Is(err, errInvalidAPIKeyScope) {
		t.Fatalf("error = %v, want errInvalidAPIKeyScope", err)
	}

	if client.got != nil {
		t.Errorf("the API was called with %+v", client.got)
	}
}
