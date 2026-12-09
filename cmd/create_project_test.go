package cmd

import (
	"context"
	"testing"

	"github.com/amp-labs/cli/request"
)

const (
	testOrgId       = "org-id"
	testProjectName = "skills-onboarding-cli-dev"
)

type fakeProjectClient struct {
	organization *request.Organization
	createdWith  *request.CreateProjectParams
}

func (f *fakeProjectClient) GetCurrentOrganization(_ context.Context) (*request.Organization, error) {
	return f.organization, nil
}

func (f *fakeProjectClient) CreateProject(
	_ context.Context,
	params *request.CreateProjectParams,
) (*request.Project, error) {
	f.createdWith = params

	return &request.Project{
		Id:      "project-id",
		Name:    params.Name,
		AppName: params.AppName,
		OrgId:   params.OrgId,
	}, nil
}

func TestCreateProjectCommandUsesCurrentOrganizationAndDefaultAppName(t *testing.T) {
	t.Parallel()

	client := &fakeProjectClient{
		organization: &request.Organization{Id: testOrgId},
	}
	cmd := newCreateProjectCmd(func(_ string) projectClient {
		return client
	})
	cmd.SetArgs([]string{testProjectName})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("execute create project command: %v", err)
	}

	want := request.CreateProjectParams{
		AppName: testProjectName,
		Name:    testProjectName,
		OrgId:   testOrgId,
	}
	if client.createdWith == nil || *client.createdWith != want {
		t.Fatalf("create project params = %#v, want %#v", client.createdWith, want)
	}
}

func TestCreateProjectCommandUsesAppNameFlag(t *testing.T) {
	t.Parallel()

	client := &fakeProjectClient{
		organization: &request.Organization{Id: testOrgId},
	}
	cmd := newCreateProjectCmd(func(_ string) projectClient {
		return client
	})
	cmd.SetArgs([]string{testProjectName, "--app-name", "Skills Onboarding CLI"})

	err := cmd.Execute()
	if err != nil {
		t.Fatalf("execute create project command: %v", err)
	}

	if client.createdWith == nil || client.createdWith.AppName != "Skills Onboarding CLI" {
		t.Fatalf("app name = %q, want %q", client.createdWith.AppName, "Skills Onboarding CLI")
	}
}
