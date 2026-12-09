package request

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

const providerAppTestAPIKey = "test-api-key"

func newProviderAppTestAPIClient(server *httptest.Server) *APIClient {
	apiKey := providerAppTestAPIKey

	return &APIClient{
		Root:      server.URL + "/v1",
		ProjectId: "skills-onboarding-cli-dev",
		APIKey:    &apiKey,
		Client:    &Client{Client: server.Client()},
	}
}

func TestCreateProviderApp(t *testing.T) {
	t.Parallel()

	wantParams := CreateProviderAppParams{
		Provider:     "asana",
		ClientId:     "test-client-id",
		ClientSecret: "test-client-secret",
		Scopes:       []string{"projects:read", "projects:write"},
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost ||
			req.URL.Path != "/v1/projects/skills-onboarding-cli-dev/provider-apps" {
			t.Errorf("request = %s %s, want POST provider-apps path", req.Method, req.URL.Path)
		}

		if req.Header.Get("X-Api-Key") != providerAppTestAPIKey {
			t.Errorf("X-Api-Key = %q, want test-api-key", req.Header.Get("X-Api-Key"))
		}

		var params CreateProviderAppParams

		err := json.NewDecoder(req.Body).Decode(&params)
		if err != nil {
			t.Errorf("decode request: %v", err)
		}

		if !createProviderAppParamsEqual(params, wantParams) {
			t.Errorf("request body = %#v, want %#v", params, wantParams)
		}

		writer.Header().Set("Content-Type", "application/json")

		// A map, not a ProviderApp: the API never returns the client secret, and gosec flags
		// marshaling a struct that has a secret field.
		err = json.NewEncoder(writer).Encode(map[string]any{
			"id":         "provider-app-id",
			"provider":   params.Provider,
			"clientId":   params.ClientId,
			"scopes":     params.Scopes,
			"projectId":  "project-id",
			"createTime": time.Date(2026, time.August, 18, 12, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	providerApp, err := newProviderAppTestAPIClient(server).CreateProviderApp(t.Context(), &wantParams)
	if err != nil {
		t.Fatalf("create provider app: %v", err)
	}

	if providerApp.Id != "provider-app-id" || providerApp.Provider != "asana" {
		t.Fatalf("provider app = %#v", providerApp)
	}

	if providerApp.ClientSecret != "" {
		t.Fatalf("provider app response contains client secret")
	}
}

func createProviderAppParamsEqual(left CreateProviderAppParams, right CreateProviderAppParams) bool {
	return left.Provider == right.Provider &&
		left.ClientId == right.ClientId &&
		left.ClientSecret == right.ClientSecret &&
		slices.Equal(left.Scopes, right.Scopes)
}

func TestUpdateProviderAppPatchesTheApp(t *testing.T) {
	t.Parallel()

	const (
		appId  = "app-to-update"
		scopes = "scopes"
	)

	var (
		gotMethod, gotPath string
		gotBody            UpdateProviderAppParams
	)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		gotMethod, gotPath = req.Method, req.URL.Path

		err := json.NewDecoder(req.Body).Decode(&gotBody)
		if err != nil {
			t.Errorf("decode request: %v", err)
		}

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"id": "` + appId + `", "provider": "asana", "scopes": ["projects:read"]}`))
	}))
	defer server.Close()

	providerApp, err := newProviderAppTestAPIClient(server).UpdateProviderApp(t.Context(), appId,
		&UpdateProviderAppParams{
			UpdateMask:  []string{scopes},
			ProviderApp: map[string]any{scopes: []string{"projects:read"}},
		})
	if err != nil {
		t.Fatalf("update provider app: %v", err)
	}

	if gotMethod != http.MethodPatch || gotPath != "/v1/projects/skills-onboarding-cli-dev/provider-apps/"+appId {
		t.Errorf("request = %s %s, want PATCH of the provider app", gotMethod, gotPath)
	}

	if !slices.Equal(gotBody.UpdateMask, []string{scopes}) || gotBody.ProviderApp[scopes] == nil {
		t.Errorf("request body = %#v, want updateMask [scopes] and the scopes", gotBody)
	}

	if providerApp.Id != appId {
		t.Errorf("provider app = %#v, want the API's response", providerApp)
	}
}
