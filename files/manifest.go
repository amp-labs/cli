package files

import (
	"errors"
	"fmt"
	"strings"

	"github.com/amp-labs/cli/openapi"
	"github.com/gertd/go-pluralize"
	"sigs.k8s.io/yaml"
)

const manifestVersion = "1.0.0"

var pluralizer = pluralize.NewClient() //nolint:gochecknoglobals

func ParseManifest(yamlData []byte) (*openapi.Manifest, error) {
	manifest := &openapi.Manifest{}

	err := yaml.Unmarshal(yamlData, manifest)
	if err != nil {
		return nil, fmt.Errorf("failed to parse yaml: %w", err)
	}

	return manifest, nil
}

// nolint: err113
func validationError(tracker *pathTracker, msg string, args ...any) error {
	err1 := fmt.Errorf(msg, args...)
	err2 := fmt.Errorf("The validation error happened at the %s", tracker.String()) //nolint:staticcheck

	return errors.Join(ErrBadManifest, err1, err2)
}

func ValidateManifest(manifest *openapi.Manifest) error {
	var tracker pathTracker

	if manifest.SpecVersion == "" {
		return validationError(tracker.PushObj("specVersion"), "The 'specVersion' field is required")
	}

	if manifest.SpecVersion != manifestVersion {
		return validationError(tracker.PushObj("specVersion"),
			"Invalid spec version: %s (only %s is supported)", manifest.SpecVersion, manifestVersion)
	}

	if len(manifest.Integrations) == 0 {
		return validationError(tracker.PushObj("integrations"),
			"No integrations found in manifest, please define at least one integration")
	}

	for idx, integ := range manifest.Integrations {
		err := validateIntegration(integ, tracker.PushObj("integrations").PushArr(idx))
		if err != nil {
			return err
		}
	}

	return nil
}

func validateProxy(proxy *openapi.IntegrationProxy, path *pathTracker) error {
	if proxy.Enabled == nil {
		return validationError(path.PushObj("enabled"), "The field 'enabled' is required")
	}

	return nil
}

func validateRead(read *openapi.IntegrationRead, path *pathTracker) error {
	path = path.PushObj("objects")

	if read.Objects == nil {
		return validationError(path, "The field 'objects' is required")
	}

	if len(*read.Objects) == 0 {
		return validationError(path, "The 'objects' field must contain at least one object")
	}

	for idx, obj := range *read.Objects {
		if obj.ObjectName == "" {
			return validationError(path.PushArr(idx).PushObj("objectName"), "The field 'objectName' is required")
		}

		if obj.Destination == "" {
			return validationError(path.PushArr(idx).PushObj("destination"), "The field 'destination' is required")
		}
	}

	return nil
}

func validateWrite(write *openapi.IntegrationWrite, path *pathTracker) error {
	path = path.PushObj("objects")

	if write.Objects == nil {
		return validationError(path, "The 'objects' field is required")
	}

	if len(*write.Objects) == 0 {
		return validationError(path, "The 'objects' field must contain at least one object")
	}

	for idx, obj := range *write.Objects {
		if obj.ObjectName == "" {
			return validationError(path.PushArr(idx).PushObj("objectName"),
				"The field 'objectName' is required")
		}
	}

	return nil
}

func validateSubscribeAssocChange(ace *openapi.AssociationChangeEvent, path *pathTracker) error {
	if ace.Enabled == nil {
		return validationError(path.PushObj("enabled"),
			"The field 'enabled' is required")
	}

	return nil
}

func validateSubscribeCreateEvent(event *openapi.CreateEvent, path *pathTracker) error {
	if event.Enabled == nil {
		return validationError(path.PushObj("enabled"),
			"The field 'enabled' is required")
	}

	return nil
}

func validateSubscribeUpdateEvent(event *openapi.UpdateEvent, path *pathTracker) error {
	if event.Enabled == nil {
		return validationError(path.PushObj("enabled"),
			"The field 'enabled' is required")
	}

	return nil
}

func validateSubscribeDeleteEvent(event *openapi.DeleteEvent, path *pathTracker) error {
	if event.Enabled == nil {
		return validationError(path.PushObj("enabled"),
			"The field 'enabled' is required")
	}

	return nil
}

//nolint:gocognit,cyclop,funlen
func validateSubscribe(sub *openapi.IntegrationSubscribe, path *pathTracker) error {
	path = path.PushObj("objects")

	if sub.Objects == nil {
		return validationError(path, "The 'objects' field is required")
	}

	if len(*sub.Objects) == 0 {
		return validationError(path, "The 'objects' field must contain at least one object")
	}

	for idx, obj := range *sub.Objects {
		if obj.ObjectName == "" {
			return validationError(path.PushArr(idx).PushObj("objectName"),
				"The field 'objectName' is required")
		}

		if obj.Destination == "" {
			return validationError(path.PushArr(idx).PushObj("destination"),
				"The field 'destination' is required")
		}

		if obj.AssociationChangeEvent != nil {
			err := validateSubscribeAssocChange(obj.AssociationChangeEvent,
				path.PushArr(idx).PushObj("associationChangeEvent"))
			if err != nil {
				return err
			}
		}

		if obj.CreateEvent != nil {
			err := validateSubscribeCreateEvent(obj.CreateEvent,
				path.PushArr(idx).PushObj("createEvent"))
			if err != nil {
				return err
			}
		}

		if obj.UpdateEvent != nil {
			err := validateSubscribeUpdateEvent(obj.UpdateEvent,
				path.PushArr(idx).PushObj("updateEvent"))
			if err != nil {
				return err
			}
		}

		if obj.DeleteEvent != nil {
			err := validateSubscribeDeleteEvent(obj.DeleteEvent,
				path.PushArr(idx).PushObj("deleteEvent"))
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func validateIntegration(integration openapi.Integration, path *pathTracker) error { //nolint:cyclop
	if integration.Name == "" {
		return validationError(path.PushObj("name"), "The field 'name' is required")
	}

	if integration.Provider == "" {
		return validationError(path.PushObj("provider"), "The field 'provider' is required")
	}

	if integration.Proxy == nil && integration.Read == nil && integration.Write == nil && integration.Subscribe == nil {
		return validationError(path, "At least one of proxy, read, write, or subscribe is required")
	}

	if integration.Proxy != nil {
		err := validateProxy(integration.Proxy, path.PushObj("proxy"))
		if err != nil {
			return err
		}
	}

	if integration.Read != nil {
		err := validateRead(integration.Read, path.PushObj("read"))
		if err != nil {
			return err
		}
	}

	if integration.Write != nil {
		err := validateWrite(integration.Write, path.PushObj("write"))
		if err != nil {
			return err
		}
	}

	if integration.Subscribe != nil {
		err := validateSubscribe(integration.Subscribe, path.PushObj("subscribe"))
		if err != nil {
			return err
		}
	}

	return nil
}

// RemovedFromRevision lists the read and subscribe objects of an integration's latest revision that a new
// integration removes, and the objects it keeps without the destination the revision set.
type RemovedFromRevision struct {
	ReadObjects                        []string
	SubscribeObjects                   []string
	ReadObjectsWithoutDestination      []string
	SubscribeObjectsWithoutDestination []string
}

// IsEmpty reports whether the new integration removes no objects and no destinations.
func (r RemovedFromRevision) IsEmpty() bool {
	return len(r.ReadObjects) == 0 && len(r.SubscribeObjects) == 0 &&
		len(r.ReadObjectsWithoutDestination) == 0 && len(r.SubscribeObjectsWithoutDestination) == 0
}

// GetRemovedFromRevision compares the read and subscribe objects of oldRevision with those of newIntegration.
// Object names match ignoring case and plurality, as the server matches them when it checks a deploy.
func GetRemovedFromRevision(oldRevision *openapi.Integration, newIntegration *openapi.Integration) RemovedFromRevision {
	var removed RemovedFromRevision

	if oldRevision == nil || newIntegration == nil {
		return removed
	}

	readNameAndDestination := func(object openapi.IntegrationObject) (string, string) {
		return object.ObjectName, object.Destination
	}

	removed.ReadObjects, removed.ReadObjectsWithoutDestination = removedObjectsAndDestinations(
		readObjects(oldRevision), readObjects(newIntegration), readNameAndDestination)

	subscribeNameAndDestination := func(object openapi.IntegrationSubscribeObject) (string, string) {
		return object.ObjectName, object.Destination
	}

	removed.SubscribeObjects, removed.SubscribeObjectsWithoutDestination = removedObjectsAndDestinations(
		subscribeObjects(oldRevision), subscribeObjects(newIntegration), subscribeNameAndDestination)

	return removed
}

// removedObjectsAndDestinations returns the objects in oldObjects that newObjects doesn't list, and the objects
// newObjects lists without a destination when oldObjects sets one.
func removedObjectsAndDestinations[T any](
	oldObjects, newObjects []T, nameAndDestination func(T) (name, destination string),
) (removedObjects, objectsWithoutDestination []string) {
	newDestinations := make(map[string]string, len(newObjects))

	// Index the new objects' destinations by normalized object name.
	for _, object := range newObjects {
		name, destination := nameAndDestination(object)
		newDestinations[normalizeObjectName(name)] = destination
	}

	// Compare each old object with the new object of the same name.
	for _, object := range oldObjects {
		name, destination := nameAndDestination(object)

		newDestination, kept := newDestinations[normalizeObjectName(name)]

		switch {
		case !kept:
			removedObjects = append(removedObjects, name)
		case destination != "" && newDestination == "":
			objectsWithoutDestination = append(objectsWithoutDestination, name)
		}
	}

	return removedObjects, objectsWithoutDestination
}

// normalizeObjectName returns the lowercase singular form of an object name.
func normalizeObjectName(name string) string {
	return strings.ToLower(pluralizer.Singular(name))
}

func readObjects(integration *openapi.Integration) []openapi.IntegrationObject {
	if integration.Read == nil || integration.Read.Objects == nil {
		return nil
	}

	return *integration.Read.Objects
}

func subscribeObjects(integration *openapi.Integration) []openapi.IntegrationSubscribeObject {
	if integration.Subscribe == nil || integration.Subscribe.Objects == nil {
		return nil
	}

	return *integration.Subscribe.Objects
}
