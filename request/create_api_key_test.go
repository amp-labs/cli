package request

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestCreateApiKeySendsLabelAndScopesToTheProject(t *testing.T) {
	t.Parallel()

	var (
		gotMethod, gotPath, gotAPIKey string
		gotBody                       CreateApiKeyParams
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("X-Api-Key")

		err := json.NewDecoder(r.Body).Decode(&gotBody)
		if err != nil {
			t.Errorf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"key":"new-secret","label":"ci","projectId":"project-id",` +
			`"active":true,"scopes":["frontend"]}`))
	}))
	defer server.Close()

	callerKey := "caller-key"
	client := &APIClient{
		Root:      server.URL + "/v1",
		ProjectId: "my-project",
		APIKey:    &callerKey,
		Client:    NewRequestClient(),
	}

	key, err := client.CreateApiKey(t.Context(), &CreateApiKeyParams{Label: "ci", Scopes: []string{"frontend"}})
	if err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/v1/projects/my-project/api-keys" {
		t.Errorf("request = %s %s, want POST /v1/projects/my-project/api-keys", gotMethod, gotPath)
	}

	if gotAPIKey != callerKey {
		t.Errorf("X-Api-Key = %q, want %q", gotAPIKey, callerKey)
	}

	if gotBody.Label != "ci" || !slices.Equal(gotBody.Scopes, []string{"frontend"}) {
		t.Errorf("request body = %+v, want label ci and scopes [frontend]", gotBody)
	}

	if key.Key != "new-secret" || key.ProjectId != "project-id" || !key.Active {
		t.Errorf("returned key = %+v, want the server's new key", key)
	}
}
