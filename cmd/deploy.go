package cmd

import (
	"context"
	"crypto/md5" //nolint:gosec
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amp-labs/cli/clerk"
	"github.com/amp-labs/cli/files"
	"github.com/amp-labs/cli/flags"
	"github.com/amp-labs/cli/logger"
	"github.com/amp-labs/cli/openapi"
	"github.com/amp-labs/cli/request"
	"github.com/amp-labs/cli/storage"
	"github.com/gertd/go-pluralize"
	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
)

var deployCmd = &cobra.Command{ //nolint:gochecknoglobals
	Use:     "deploy <ampYamlSourcePath>",
	Aliases: []string{"deploy:integration"},
	Short:   "Deploy changes to integrations",
	Long:    "Deploy changes to integrations, you can either provide a path to the folder that contains amp.yaml or a path to the file itself", //nolint:lll
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		projectId := flags.GetProjectOrFail()
		apiKey := flags.GetAPIKey()

		zipResult, err := files.Zip(args[0])
		if err != nil {
			if errors.Is(err, files.ErrBadManifest) {
				fmt.Fprint(os.Stdout, err.Error()+"\n")
				os.Exit(1)
			} else {
				logger.FatalErr("Unable to zip the source", err)
			}
		}

		// nosemgrep: go.lang.security.audit.crypto.use_of_weak_crypto.use-of-md5
		hash := md5.New() //nolint:gosec

		hash.Write(zipResult.Data)
		md5Bytes := hash.Sum(nil)
		md5String := base64.StdEncoding.EncodeToString(md5Bytes)

		client := request.NewAPIClient(projectId, &apiKey)

		// The server rejects a deploy that removes objects or destinations installations use unless it is
		// destructive, so ask the user to confirm the removal before deploying.
		destructive, err := confirmObjectRemoval(cmd.Context(), client, zipResult.Manifest)
		if err != nil {
			logger.FatalErr("Deployment cancelled", err)
		}

		signed, err := client.GetPreSignedUploadURL(cmd.Context(), md5String)
		if err != nil {
			if errors.Is(err, clerk.ErrNoSessions) {
				logger.FatalErr("Authenticated session has expired, please log in using amp login", err)
			} else {
				logger.FatalErr("Unable to get pre-signed upload URL", err)
			}

			logger.FatalErr("Unable to get pre-signed upload URL", err)
		}

		err = storage.Upload(cmd.Context(), zipResult.Data, signed.URL, md5String)
		if err != nil {
			logger.FatalErr("Unable to upload to Google Cloud Storage", err)
		}

		if !strings.HasPrefix(signed.Path, "/") {
			signed.Path = "/" + signed.Path
		}

		gcsURL := fmt.Sprintf("gs://%s%s", signed.Bucket, signed.Path)

		logger.Debugf("Uploaded to %v", gcsURL)

		integrations, err := client.BatchUpsertIntegrations(cmd.Context(),
			request.BatchUpsertIntegrationsParams{
				SourceZipURL: gcsURL,
				Destructive:  destructive,
			})
		if err != nil {
			logger.FatalErr(
				"Unable to deploy integrations, you can run the command again with '--debug' flag to troubleshoot.\n",
				err,
			)
		}

		names := make([]string, len(integrations))
		for idx, i := range integrations {
			names[idx] = i.Name
		}

		if len(names) == 0 {
			logger.Infof("No integrations were found in the source file.\n")
		} else if len(names) == 1 {
			logger.Infof("Successfully deployed your integration %s.\n", names[0])
		} else {
			logger.Infof("Successfully deployed your integrations %s.\n", strings.Join(names, ", "))
		}
	},
}

var errDeploymentCancelled = errors.New("user cancelled deployment")

type groupInfo struct {
	name string
	ref  string
}

// confirmObjectRemoval lists the integrations whose new revision removes objects or destinations while they
// have installations, and asks the user to confirm removing them from every installation. It returns true
// when the deploy must be destructive.
func confirmObjectRemoval(
	ctx context.Context, client *request.APIClient, newManifest *openapi.Manifest,
) (bool, error) {
	integrations, err := client.ListIntegrations(ctx)
	if err != nil {
		logger.Debugf("Unable to list integrations to check for removed objects: %v", err)

		return false, nil
	}

	var integrationsWithRemovedObjects []integrationRemovedObjectsInfo

	// Collect the integrations that remove objects or destinations and have at least one installation.
	for _, newInteg := range newManifest.Integrations {
		info := getIntegrationRemovedObjectsInfo(ctx, client, integrations, newInteg)

		if info != nil && info.installationCount > 0 {
			integrationsWithRemovedObjects = append(integrationsWithRemovedObjects, *info)
		} else if info != nil && info.installationCount == 0 {
			logger.Debugf(
				"Skipping confirmation with user about removing objects from integration '%s' because it has 0 installations",
				info.integrationName,
			)
		}
	}

	if len(integrationsWithRemovedObjects) == 0 {
		return false, nil
	}

	choice, err := promptUserConfirmationGlobal(integrationsWithRemovedObjects)
	if err != nil {
		return false, err
	}

	if choice == choiceCancel {
		return false, errDeploymentCancelled
	}

	return true, nil
}

type integrationRemovedObjectsInfo struct {
	integrationName   string
	removed           files.RemovedFromRevision
	installationCount int
	sampleGroups      []groupInfo
}

func getIntegrationRemovedObjectsInfo(
	ctx context.Context,
	client *request.APIClient,
	existingIntegrations []*request.Integration,
	newInteg openapi.Integration,
) *integrationRemovedObjectsInfo {
	// If the integration doesn't exist or doesn't have a latest revision, then
	// there's nothing to check for removed objects.
	existingInteg := findIntegrationByName(existingIntegrations, newInteg.Name)
	if existingInteg == nil || existingInteg.LatestRevision == nil {
		return nil
	}

	removed := files.GetRemovedFromRevision(&existingInteg.LatestRevision.Content, &newInteg)
	if removed.IsEmpty() {
		return nil
	}

	installations, err := client.ListInstallations(ctx, existingInteg.Id)
	if err != nil {
		logger.Debugf("Unable to list installations for integration %s: %v", existingInteg.Id, err)
	}

	// Extract group names and refs for display (max 5)
	const maxSampleGroups = 5

	groups := make([]groupInfo, 0, maxSampleGroups)

	for _, inst := range installations {
		if inst.Group == nil {
			continue
		}

		// Use groupName if available, otherwise default to groupRef
		name := inst.Group.GroupName
		if name == "" {
			name = inst.Group.GroupRef
		}

		groups = append(groups, groupInfo{
			name: name,
			ref:  inst.Group.GroupRef,
		})

		if len(groups) >= maxSampleGroups {
			break
		}
	}

	return &integrationRemovedObjectsInfo{
		integrationName:   newInteg.Name,
		removed:           removed,
		installationCount: len(installations),
		sampleGroups:      groups,
	}
}

func findIntegrationByName(integrations []*request.Integration, name string) *request.Integration {
	for _, integ := range integrations {
		if integ.Name == name {
			return integ
		}
	}

	return nil
}

type userChoice int

const (
	choiceRemove userChoice = iota
	choiceCancel
)

func promptUserConfirmationGlobal(integrations []integrationRemovedObjectsInfo) (userChoice, error) {
	logger.Info("")
	logger.Info(formatGlobalPromptMessage(integrations))

	const cancelChoiceIndex = 1

	selectPrompt := promptui.Select{
		Label: "Select",
		Items: []string{
			"Remove these from all installations & continue deployment",
			"Cancel current deployment",
		},
		CursorPos: cancelChoiceIndex, // Default to canceling
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
	}

	index, selectedItem, err := selectPrompt.Run()
	if err != nil {
		return choiceCancel, err
	}

	if index == cancelChoiceIndex {
		logger.Info("")

		return choiceCancel, nil
	}

	logger.Infof("\nYou selected: %s", selectedItem)

	confirmPrompt := promptui.Prompt{
		Label:     "Confirm? (enter 'y' or 'n')",
		IsConfirm: true,
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
	}

	_, err = confirmPrompt.Run()
	if err != nil {
		// User said no or aborted
		logger.Info("")

		return choiceCancel, fmt.Errorf("confirmation cancelled: %w", err)
	}

	logger.Info("")

	return choiceRemove, nil
}

// formatGlobalPromptMessage lists, for each integration, what the deployment removes and the installations it
// affects, then what removing them does to installations.
func formatGlobalPromptMessage(integrations []integrationRemovedObjectsInfo) string {
	pluralizer := pluralize.NewClient()

	var message strings.Builder

	message.WriteString("⚠️  This deployment removes objects or destinations that installations use.\n")

	// List the removed objects and destinations of each integration.
	for _, info := range integrations {
		installationWord := pluralizer.Pluralize("installation", info.installationCount, false)

		fmt.Fprintf(&message, "\n   Integration '%s' (%d %s):",
			info.integrationName, info.installationCount, installationWord)

		writeRemovedList(&message, "Read objects removed", info.removed.ReadObjects)
		writeRemovedList(&message, "Subscribe objects removed", info.removed.SubscribeObjects)
		writeRemovedList(&message, "Read objects without their destination", info.removed.ReadObjectsWithoutDestination)
		writeRemovedList(&message, "Subscribe objects without their destination",
			info.removed.SubscribeObjectsWithoutDestination)

		if len(info.sampleGroups) > 0 {
			message.WriteString("\n     Installations:")
			message.WriteString(formatAffectedInstallations(info.sampleGroups, info.installationCount))
		}

		message.WriteString("\n")
	}

	message.WriteString("\n   Continuing deploys with destructive=true, which changes every installation:\n" +
		"     - Read objects removed: scheduled reads of these objects stop.\n" +
		"     - Subscribe objects removed: these objects are removed from installation configs and unsubscribed.\n" +
		"     - Objects without their destination: installations that don't set their own destination for these\n" +
		"       objects have no destination to deliver them to.\n")

	if len(integrations) > 1 {
		message.WriteString("\n   Note: To remove objects from some integrations & not all, " +
			"deploy changes to one integration at a time.\n")
	}

	message.WriteString("\n❓ Do you want to remove these from all installations?")

	return message.String()
}

// writeRemovedList writes one line naming the objects under label, or nothing when there are none.
func writeRemovedList(message *strings.Builder, label string, objects []string) {
	if len(objects) == 0 {
		return
	}

	fmt.Fprintf(message, "\n     - %s: %s", label, strings.Join(objects, ", "))
}

func formatAffectedInstallations(groups []groupInfo, totalCount int) string {
	var result strings.Builder
	for _, g := range groups {
		fmt.Fprintf(&result, "\n       - %s (%s)", g.name, g.ref)
	}

	if totalCount > len(groups) {
		fmt.Fprintf(&result, "\n       - and %d more", totalCount-len(groups))
	}

	return result.String()
}

func init() {
	rootCmd.AddCommand(deployCmd)
}
