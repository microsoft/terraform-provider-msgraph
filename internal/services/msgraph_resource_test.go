package services_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/microsoft/terraform-provider-msgraph/internal/acceptance"
	"github.com/microsoft/terraform-provider-msgraph/internal/acceptance/check"
	"github.com/microsoft/terraform-provider-msgraph/internal/clients"
	"github.com/microsoft/terraform-provider-msgraph/internal/utils"
)

func defaultIgnores() []string {
	return []string{"body", "output", "retry"}
}

type MSGraphTestResource struct{}

func TestAcc_ResourceBasic(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.basic(data),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^applications/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
		{
			Config:   r.basicImportIdentityWithBody(data),
			PlanOnly: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPreRefresh: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("msgraph_resource.imported", plancheck.ResourceActionNoop),
				},
			},
		},
	})
}

func TestAcc_ResourceUpdate(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.basic(data),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^applications/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
		{
			Config: r.basicUpdate(data),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^applications/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
	})
}

func TestAcc_ResourceGroupMember(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	// This API has a known issue where service principals are not listed as group members in v1.0. As a workaround,
	// use this API on the beta endpoint or use the /groups/{id}?$expand=members API. For more information,
	// see the related known issue: https://developer.microsoft.com/en-us/graph/known-issues/?search=25984
	importStep := data.ImportStepWithImportStateIdFunc(r.ImportIdFuncWithBetaApiVersion, defaultIgnores()...)
	importStep.ImportStateVerify = false
	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.groupMember(),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("id").MatchesOtherKey(check.That("msgraph_resource.servicePrincipal_application").Key("id")),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^groups/[a-f0-9\-]+/members/[a-f0-9\-]+$`)),
			),
		},
		importStep,
	})
}

func TestAcc_ResourceGroupMemberImport(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.groupMember(),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
			),
		},
		{
			Config:             r.groupMember(),
			ResourceName:       data.ResourceName,
			ImportState:        true,
			ImportStateKind:    resource.ImportBlockWithID,
			ImportStateIdFunc:  r.ImportIdFuncWithBetaApiVersion,
			ExpectNonEmptyPlan: true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(data.ResourceName, plancheck.ResourceActionUpdate),
				},
			},
		},
		{
			Config:   r.groupMemberImportIdentityWithProperties(),
			PlanOnly: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPreRefresh: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("msgraph_resource.imported", plancheck.ResourceActionNoop),
				},
			},
		},
	})
}

func TestAcc_ResourceIgnoreMissingProperty(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.groupOwnerBind("My Group Owners Bind"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^groups/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
	})
}

func TestAcc_ResourceGroupOwnerBind_UpdateDisplayName(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	importStep := data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...)
	importStep.ImportStateVerify = false

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.groupOwnerBind("My Group Owners Bind"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^groups/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
		{
			Config: r.groupOwnerBind("My Group Owners Bind Updated"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^groups/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
	})
}

func TestAcc_ResourceRetry(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.withRetry(),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^applications/[a-f0-9\-]+$`)),
			),
		},
		data.ImportStepWithImportStateIdFunc(r.ImportIdFunc, defaultIgnores()...),
	})
}

func TestAcc_ResourceRetryOnThrottle(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.throttleRetry(60),
			Check: resource.ComposeTestCheckFunc(
				check.That(fmt.Sprintf("%s.0", data.ResourceName)).Exists(r),
				check.That(fmt.Sprintf("%s.0", data.ResourceName)).Key("id").IsUUID(),
				check.That(fmt.Sprintf("%s.%d", data.ResourceName, 59)).Exists(r),
				check.That(fmt.Sprintf("%s.%d", data.ResourceName, 59)).Key("id").IsUUID(),
			),
		},
	})
}

func TestAcc_ResourceTimeouts_Create(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.withCreateTimeout(),
			// Creating with 1ns should fail quickly with a deadline exceeded error
			ExpectError: regexp.MustCompile(`context deadline exceeded`),
		},
	})
}

func TestAcc_ResourceTimeouts_Update(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.basic(data),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^applications/[a-f0-9\-]+$`)),
			),
		},
		{
			Config:      r.withUpdateTimeout(),
			ExpectError: regexp.MustCompile(`context deadline exceeded`),
		},
	})
}

func TestAcc_ResourceNamedLocationWithODataType(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.namedLocation("Example Named Location", []string{"1.2.3.4/32", "1.2.3.5/32"}),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
		{
			Config: r.namedLocation("Updated Named Location", []string{"1.2.3.4/32", "1.2.3.5/32"}),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
		{
			Config: r.namedLocation("Updated Named Location", []string{"1.2.3.4/32"}),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
	})
}

func TestAcc_ResourceWithPutUpdateMethod(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.updateMethod("Example Policy"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
		{
			Config: r.updateMethod("Updated Example Policy"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
	})
}

func TestAcc_ResourceWithPutCreateMethod(t *testing.T) {
	partnerTenantID := os.Getenv("ARM_CROSS_TENANT_ACCESS_POLICY_PARTNER_TENANT_ID")
	if partnerTenantID == "" {
		t.Skip("Skipping as `ARM_CROSS_TENANT_ACCESS_POLICY_PARTNER_TENANT_ID` is not specified")
	}

	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.createMethod(partnerTenantID),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("resource_url").MatchesRegex(regexp.MustCompile(`^policies/crossTenantAccessPolicy/partners/[a-f0-9\-]+/identitySynchronization$`)),
			),
		},
	})
}

func TestAcc_ResourceFederatedIdentityCredentialClaimsExpression(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.federatedIdentityCredentialClaimsExpression("claims['sub'] matches 'repo:contoso/*' and claims['repository_id'] eq '123456'"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
		{
			Config: r.federatedIdentityCredentialClaimsExpression("claims['sub'] matches 'repo:contoso/contoso-repo:*' and claims['repository_id'] eq '123456'"),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
	})
}

func TestAcc_ResourceRemoveNestedKey(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.applicationOptionalClaims(`idToken = [{ name = "email" }]`),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("output.idToken").HasValue("email"),
			),
		},
		{
			Config: r.applicationOptionalClaims(""),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("output.accessToken").HasValue("email"),
				check.That(data.ResourceName).Key("output.idToken").DoesNotExist(),
			),
		},
	})
}

func TestAcc_ResourceImport_InvalidIDFormat(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.basic(data),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
			),
		},
		{
			ResourceName:      data.ResourceName,
			ImportState:       true,
			ImportStateId:     "00000000-0000-0000-0000-000000000000", // Invalid: just an ID without path
			ExpectError:       regexp.MustCompile(`Invalid Import ID`),
			ImportStateVerify: false,
		},
	})
}

func TestAcc_ResourceApplicationRemovesPasswordCredentials(t *testing.T) {
	data := acceptance.BuildTestData(t, "msgraph_resource", "test")

	r := MSGraphTestResource{}

	data.ResourceTest(t, r, []resource.TestStep{
		{
			Config: r.applicationWithPasswordCredentials(true),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
		{
			Config: r.applicationWithPasswordCredentials(false),
			Check: resource.ComposeTestCheckFunc(
				check.That(data.ResourceName).Exists(r),
				check.That(data.ResourceName).Key("id").IsUUID(),
			),
		},
	})
}

func (r MSGraphTestResource) Exists(ctx context.Context, client *clients.Client, state *terraform.InstanceState) (*bool, error) {
	apiVersion := state.Attributes["api_version"]
	url := state.Attributes["url"]

	if strings.Contains(url, "/$ref") {
		collectionUrl := strings.TrimSuffix(url, "/$ref")
		found := false

		referenceIds, err := client.MSGraphClient.ListRefIDs(ctx, collectionUrl, "beta", clients.DefaultRequestOptions())
		if err != nil {
			if utils.ResponseErrorWasNotFound(err) {
				return &found, nil
			}
			return nil, err
		}

		// Check if state.ID exists in the responseBody
		for _, refId := range referenceIds {
			if refId == state.ID {
				found = true
				break
			}
		}
		return &found, nil
	}

	checkUrl := state.Attributes["resource_url"]
	if checkUrl == "" {
		checkUrl = fmt.Sprintf("%s/%s", url, state.ID)
	}
	_, err := client.MSGraphClient.Read(ctx, checkUrl, apiVersion, clients.DefaultRequestOptions())
	if err == nil {
		b := true
		return &b, nil
	}
	if utils.ResponseErrorWasNotFound(err) {
		b := false
		return &b, nil
	}
	return nil, fmt.Errorf("checking for presence of existing %s(api_version=%s) resource: %w", state.ID, apiVersion, err)
}

func (r MSGraphTestResource) ImportIdFuncWithBetaApiVersion(tfState *terraform.State) (string, error) {
	state := tfState.RootModule().Resources["msgraph_resource.test"].Primary
	url := state.Attributes["url"]
	if !strings.Contains(url, "/$ref") {
		return fmt.Sprintf("%s/%s?api-version=beta", url, state.ID), nil
	}
	return strings.ReplaceAll(url, "/$ref", fmt.Sprintf("/%s/$ref", state.ID)) + "?api-version=beta", nil
}

func (r MSGraphTestResource) ImportIdFunc(tfState *terraform.State) (string, error) {
	state := tfState.RootModule().Resources["msgraph_resource.test"].Primary
	url := state.Attributes["url"]
	if !strings.Contains(url, "/$ref") {
		return fmt.Sprintf("%s/%s", url, state.ID), nil
	}
	return strings.ReplaceAll(url, "/$ref", fmt.Sprintf("/%s/$ref", state.ID)), nil
}

func (r MSGraphTestResource) basic(data acceptance.TestData) string {
	return `
resource "msgraph_resource" "test" {
  url = "applications"
  body = {
    displayName = "Demo App"
  }
}
`
}

func (r MSGraphTestResource) basicImportIdentityWithBody(data acceptance.TestData) string {
	return fmt.Sprintf(`
%s

import {
  to = msgraph_resource.imported
  identity = {
    url = "applications"
    id  = msgraph_resource.test.id
    body = jsonencode({
      displayName = null
    })
  }
}

resource "msgraph_resource" "imported" {
  url = "applications"
  body = {
    displayName = "Demo App"
  }
}
`, r.basic(data))
}

func (r MSGraphTestResource) basicUpdate(data acceptance.TestData) string {
	return `
resource "msgraph_resource" "test" {
  url = "applications"
  body = {
    displayName = "Demo App Updated"
  }
}
`
}

func (r MSGraphTestResource) groupMember() string {
	return `
resource "msgraph_resource" "application" {
  url = "applications"
  body = {
    displayName = "My Application"
  }
  response_export_values = {
    appId = "appId"
  }
}

resource "msgraph_resource" "servicePrincipal_application" {
  url = "servicePrincipals"
  body = {
    appId = msgraph_resource.application.output.appId
  }
}

resource "msgraph_resource" "group" {
  url = "groups"
  body = {
    displayName     = "My Group"
    mailEnabled     = false
    mailNickname    = "mygroup"
    securityEnabled = true
  }
}

resource "msgraph_resource" "test" {
  url         = "groups/${msgraph_resource.group.id}/members/$ref"
  api_version = "beta"
  body = {
    "@odata.id" = "https://graph.microsoft.com/v1.0/directoryObjects/${msgraph_resource.servicePrincipal_application.id}"
  }
}
`
}

func (r MSGraphTestResource) groupMemberImportIdentityWithProperties() string {
	return fmt.Sprintf(`
%s

import {
  to = msgraph_resource.imported
  identity = {
    url         = "groups/${msgraph_resource.group.id}/members/$ref"
    id          = msgraph_resource.servicePrincipal_application.id
    api_version = "beta"
    body = jsonencode({
      "@odata.id" = null
    })
  }
}

resource "msgraph_resource" "imported" {
  url         = "groups/${msgraph_resource.group.id}/members/$ref"
  api_version = "beta"
  body = {
    "@odata.id" = "https://graph.microsoft.com/beta/directoryObjects/${msgraph_resource.servicePrincipal_application.id}"
  }
}
`, r.groupMember())
}

func (r MSGraphTestResource) groupOwnerBind(displayName string) string {
	return fmt.Sprintf(`
resource "msgraph_resource" "application" {
  url = "applications"
  body = {
    displayName = "My Application"
  }
  response_export_values = {
    appId = "appId"
  }
}

resource "msgraph_resource" "servicePrincipal_application" {
  url = "servicePrincipals"
  body = {
    appId = msgraph_resource.application.output.appId
  }
}

resource "msgraph_resource" "test" {
  url = "groups"
  body = {
    displayName     = "%s"
    mailEnabled     = false
    mailNickname    = "mygroup-owners-bind"
    securityEnabled = true
    "owners@odata.bind" = [
      "https://graph.microsoft.com/v1.0/directoryObjects/${msgraph_resource.servicePrincipal_application.id}"
    ]
  }
}
`, displayName)
}

func (r MSGraphTestResource) withRetry() string {
	return `
resource "msgraph_resource" "test" {
  url = "applications"
  body = {
    displayName = "Demo App Retry"
  }
  retry = {
    error_message_regex = [
      "temporary error",
      ".*throttl.*",
    ]
  }
}`
}

func (r MSGraphTestResource) throttleRetry(count int) string {
	return fmt.Sprintf(`
resource "msgraph_resource" "test" {
  count = %d

  url         = "identity/conditionalAccess/namedLocations"
  api_version = "beta"

  body = {
    "@odata.type" = "#microsoft.graph.ipNamedLocation"
    displayName   = "acctest-retry-${count.index}"
    isTrusted     = false
    ipRanges = [
      {
        "@odata.type" = "#microsoft.graph.iPv4CidrRange"
        cidrAddress   = "203.0.113.${count.index + 1}/32"
      }
    ]
  }
}
`, count)
}

func (r MSGraphTestResource) withCreateTimeout() string {
	return `
resource "msgraph_resource" "test" {
  url = "applications"
  timeouts {
    create = "1ns"
  }
  body = {
    displayName = "Demo App Timeout Create"
  }
}
`
}

func (r MSGraphTestResource) withUpdateTimeout() string {
	return `
resource "msgraph_resource" "test" {
  url = "applications"
  timeouts {
    update = "1ns"
  }
  body = {
    displayName = "Demo App Updated Timeout Update"
  }
}
`
}

func (r MSGraphTestResource) namedLocation(displayName string, cidrAddresses []string) string {
	ipRangesConfig := ""
	for i, cidr := range cidrAddresses {
		if i > 0 {
			ipRangesConfig += ",\n      "
		}
		ipRangesConfig += fmt.Sprintf(`{
        "@odata.type" = "#microsoft.graph.iPv4CidrRange"
        cidrAddress   = "%s"
      }`, cidr)
	}

	return fmt.Sprintf(`
resource "msgraph_resource" "test" {
  url = "identity/conditionalAccess/namedLocations"
  body = {
    displayName = "%s"
    ipRanges = [
      %s
    ]
    isTrusted     = false
    "@odata.type" = "#microsoft.graph.ipNamedLocation"
  }
}
`, displayName, ipRangesConfig)
}

func (r MSGraphTestResource) updateMethod(displayName string) string {
	return fmt.Sprintf(`


resource "msgraph_resource" "group_example" {
  url = "groups"
  body = {
    displayName     = "group-name"
    mailEnabled     = false
    mailNickname    = "group-name"
    securityEnabled = true
  }
}

resource "msgraph_resource" "catalog_example" {
  url = "identityGovernance/entitlementManagement/catalogs"
  body = {
    displayName = "example-catalog"
    description = "Example catalog"
  }
}

resource "msgraph_resource" "access_package_example" {
  url         = "identityGovernance/entitlementManagement/accessPackages"
  api_version = "beta"
  body = {
    catalogId   = msgraph_resource.catalog_example.id
    displayName = "access-package"
    description = "Access Package"
  }
}

resource "msgraph_resource" "test" {
  url           = "identityGovernance/entitlementManagement/accessPackageAssignmentPolicies"
  api_version   = "beta"
  update_method = "PUT"
  body = {
    accessPackageId = msgraph_resource.access_package_example.id
    displayName     = "%[1]s"
    description     = "My assignment %[1]s"
    expiration = {
      type     = "afterDuration"
      duration = "P90D"
    }
    requestorSettings = {
      scopeType = "AllExistingDirectoryMemberUsers"
    }
    requestApprovalSettings = {
      isApprovalRequired = true
      approvalStages = [
        {
          approvalStageTimeOutInDays = 14
          primaryApprovers = [
            {
              "@odata.type" = "#microsoft.graph.groupMembers"
              groupId       = msgraph_resource.group_example.id
              description   = "group-name"
            }
          ]
        }
      ]
    }
    reviewSettings = {
      isEnabled          = true
      expirationBehavior = "keepAccess"
      isSelfReview       = true
      schedule = {
        startDateTime = "2025-12-12T00:00:00Z"
        recurrence = {
          pattern = {
            type     = "weekly"
            interval = 1
          }
          range = {
            type      = "noEnd"
            startDate = "2025-12-12"
          }
        }
      }
    }
    questions = [
      {
        "@odata.type" = "#microsoft.graph.accessPackageTextInputQuestion"
        text = {
          defaultText = "hello, how are you?"
        }
        isRequired = false
      }
    ]
  }
}
`, displayName)
}

func (r MSGraphTestResource) createMethod(partnerTenantID string) string {
	return fmt.Sprintf(`
resource "msgraph_resource" "partner" {
  url = "policies/crossTenantAccessPolicy/partners"
  body = {
    tenantId = %[1]q
  }
}

resource "msgraph_resource" "test" {
  url           = "policies/crossTenantAccessPolicy/partners/${msgraph_resource.partner.id}/identitySynchronization"
  create_method = "PUT"
  body = {
    displayName     = "My Sync"
    userSyncInbound = { isSyncAllowed = true }
  }
}
`, partnerTenantID)
}

func (r MSGraphTestResource) federatedIdentityCredentialClaimsExpression(value string) string {
	return fmt.Sprintf(`
resource "msgraph_resource" "application" {
  url         = "applications"
  api_version = "beta"
  body = {
    displayName = "acctest-fic-claims-app"
  }
}

resource "msgraph_resource" "test" {
  url         = "applications/${msgraph_resource.application.id}/federatedIdentityCredentials"
  api_version = "beta"
  body = {
    name      = "acctest-github-federated-oidc"
    issuer    = "https://token.actions.githubusercontent.com"
    audiences = ["api://AzureADTokenExchange"]
    claimsMatchingExpression = {
      value           = "%s"
      languageVersion = 1
    }
  }
}
`, value)
}

func (r MSGraphTestResource) applicationOptionalClaims(idToken string) string {
	return fmt.Sprintf(`
resource "msgraph_resource" "test" {
  url = "applications"
  body = {
    displayName = "My Application"
    optionalClaims = {
      accessToken = [{ name = "email" }]
      %s
    }
  }
  response_export_values = {
    accessToken = "optionalClaims.accessToken[0].name"
    idToken     = "optionalClaims.idToken[0].name"
  }
}
`, idToken)
}

func (r MSGraphTestResource) applicationWithPasswordCredentials(enabled bool) string {
	passwordCredential := ""
	if enabled {
		passwordCredential = `
	  {
		displayName = "first credential"
	  }`
	}

	return fmt.Sprintf(`
resource "msgraph_resource" "test" {
  url = "applications"

  body = {
    displayName = "My Application"
    passwordCredentials = [
      %s
    ]
  }
}
`, passwordCredential)
}
