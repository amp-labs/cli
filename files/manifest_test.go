package files

import (
	"reflect"
	"sync"
	"testing"

	"github.com/amp-labs/cli/openapi"
)

const (
	objAccounts = "accounts"
	objContacts = "contacts"

	accountsWebhook = "accountsWebhook"
	contactsWebhook = "contactsWebhook"
)

func TestGetRemovedFromRevision(t *testing.T) {
	t.Parallel()

	readIntegration := func(objectNames ...string) *openapi.Integration {
		objects := make([]openapi.IntegrationObject, 0, len(objectNames))
		for _, name := range objectNames {
			objects = append(objects, openapi.IntegrationObject{ObjectName: name})
		}

		return &openapi.Integration{Read: &openapi.IntegrationRead{Objects: &objects}}
	}

	subscribeIntegration := func(objects ...openapi.IntegrationSubscribeObject) *openapi.Integration {
		return &openapi.Integration{Subscribe: &openapi.IntegrationSubscribe{Objects: &objects}}
	}

	tests := []struct {
		name        string
		oldRevision *openapi.Integration
		newInteg    *openapi.Integration
		want        RemovedFromRevision
	}{
		{
			name:        "no read objects removed",
			oldRevision: readIntegration("Accounts", objContacts),
			newInteg:    readIntegration(objAccounts, objContacts),
		},
		{
			name:        "one read object removed, names match ignoring case",
			oldRevision: readIntegration("AccounTs", objContacts),
			newInteg:    readIntegration(objAccounts),
			want:        RemovedFromRevision{ReadObjects: []string{objContacts}},
		},
		{
			name:        "read object names match ignoring plurality",
			oldRevision: readIntegration(objContacts),
			newInteg:    readIntegration("contact"),
		},
		{
			name:        "all read objects removed",
			oldRevision: readIntegration(objAccounts, objContacts),
			newInteg:    &openapi.Integration{},
			want:        RemovedFromRevision{ReadObjects: []string{objAccounts, objContacts}},
		},
		{
			name:        "no old read objects",
			oldRevision: &openapi.Integration{},
			newInteg:    readIntegration(objAccounts),
		},
		{
			name:        "nil old revision",
			oldRevision: nil,
			newInteg:    readIntegration(objAccounts),
		},
		{
			name: "subscribe object removed",
			oldRevision: subscribeIntegration(
				openapi.IntegrationSubscribeObject{ObjectName: objAccounts, Destination: accountsWebhook},
				openapi.IntegrationSubscribeObject{ObjectName: objContacts, Destination: contactsWebhook},
			),
			newInteg: subscribeIntegration(
				openapi.IntegrationSubscribeObject{ObjectName: "Account", Destination: accountsWebhook},
			),
			want: RemovedFromRevision{SubscribeObjects: []string{objContacts}},
		},
		{
			name: "read and subscribe destinations removed",
			oldRevision: &openapi.Integration{
				Read: &openapi.IntegrationRead{Objects: &[]openapi.IntegrationObject{
					{ObjectName: objAccounts, Destination: accountsWebhook},
				}},
				Subscribe: &openapi.IntegrationSubscribe{Objects: &[]openapi.IntegrationSubscribeObject{
					{ObjectName: objContacts, Destination: contactsWebhook},
				}},
			},
			newInteg: &openapi.Integration{
				Read: &openapi.IntegrationRead{Objects: &[]openapi.IntegrationObject{
					{ObjectName: objAccounts},
				}},
				Subscribe: &openapi.IntegrationSubscribe{Objects: &[]openapi.IntegrationSubscribeObject{
					{ObjectName: objContacts},
				}},
			},
			want: RemovedFromRevision{
				ReadObjectsWithoutDestination:      []string{objAccounts},
				SubscribeObjectsWithoutDestination: []string{objContacts},
			},
		},
		{
			name: "changed destination is not a removal",
			oldRevision: subscribeIntegration(
				openapi.IntegrationSubscribeObject{ObjectName: objContacts, Destination: contactsWebhook},
			),
			newInteg: subscribeIntegration(
				openapi.IntegrationSubscribeObject{ObjectName: objContacts, Destination: "otherWebhook"},
			),
		},
		{
			name:        "object that had no destination keeps none",
			oldRevision: subscribeIntegration(openapi.IntegrationSubscribeObject{ObjectName: objContacts}),
			newInteg:    subscribeIntegration(openapi.IntegrationSubscribeObject{ObjectName: objContacts}),
		},
	}

	var wg sync.WaitGroup

	for _, testCase := range tests {
		wg.Go(func() {
			got := GetRemovedFromRevision(testCase.oldRevision, testCase.newInteg)

			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("%s: GetRemovedFromRevision() = %+v, want %+v", testCase.name, got, testCase.want)
			}
		})
	}

	wg.Wait()
}
