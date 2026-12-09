package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/microsoft/terraform-provider-msgraph/internal/clients"
	"github.com/microsoft/terraform-provider-msgraph/internal/docstrings"
	"github.com/microsoft/terraform-provider-msgraph/internal/dynamic"
	"github.com/microsoft/terraform-provider-msgraph/internal/retry"
	"github.com/microsoft/terraform-provider-msgraph/internal/utils"
	"github.com/microsoft/terraform-provider-msgraph/internal/utils/consistency"
)

const FlagMoveState = "move_state"

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                     = &MSGraphResource{}
	_ resource.ResourceWithImportState      = &MSGraphResource{}
	_ resource.ResourceWithIdentity         = &MSGraphResource{}
	_ resource.ResourceWithConfigValidators = &MSGraphResource{}
	_ resource.ResourceWithModifyPlan       = &MSGraphResource{}
	_ resource.ResourceWithMoveState        = &MSGraphResource{}
)

func NewMSGraphResource() resource.Resource {
	return &MSGraphResource{}
}

// MSGraphResource defines the resource implementation.
type MSGraphResource struct {
	client *clients.MSGraphClient
}

func (r *MSGraphResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{}
}

// MSGraphResourceModel describes the resource data model.
type MSGraphResourceModel struct {
	Id                    types.String      `tfsdk:"id"`
	ResourceUrl           types.String      `tfsdk:"resource_url"`
	ApiVersion            types.String      `tfsdk:"api_version"`
	Url                   types.String      `tfsdk:"url"`
	Body                  types.Dynamic     `tfsdk:"body"`
	IgnoreMissingProperty types.Bool        `tfsdk:"ignore_missing_property"`
	CreateQueryParameters types.Map         `tfsdk:"create_query_parameters"`
	UpdateQueryParameters types.Map         `tfsdk:"update_query_parameters"`
	ReadQueryParameters   types.Map         `tfsdk:"read_query_parameters"`
	DeleteQueryParameters types.Map         `tfsdk:"delete_query_parameters"`
	ResponseExportValues  map[string]string `tfsdk:"response_export_values"`
	Retry                 retry.Value       `tfsdk:"retry"`
	Output                types.Dynamic     `tfsdk:"output"`
	Timeouts              timeouts.Value    `tfsdk:"timeouts"`
	UpdateMethod          types.String      `tfsdk:"update_method"`
	CreateMethod          types.String      `tfsdk:"create_method"`
}

type MSGraphResourceIdentityModel struct {
	Id               types.String `tfsdk:"id"`
	Url              types.String `tfsdk:"url"`
	ApiVersion       types.String `tfsdk:"api_version"`
	ImportProperties types.List   `tfsdk:"import_properties"`
}

func (r *MSGraphResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource"
}

func (r *MSGraphResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The ID of the Microsoft Graph resource.",
			},
			"url": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The URL of the Microsoft Graph resource (e.g., `applications` or `groups/{group-id}/members/$ref`).",
			},
			"api_version": identityschema.StringAttribute{
				OptionalForImport: true,
				Description:       "The API version of the Microsoft Graph resource (`v1.0` or `beta`). Defaults to `v1.0`.",
			},
			"import_properties": identityschema.ListAttribute{
				ElementType:       types.StringType,
				OptionalForImport: true,
				Description:       "A list of property names or slash-separated paths to import into `body` in state (e.g., `[\"displayName\", \"web/redirectUris\"]`).",
			},
		},
	}
}

func (r *MSGraphResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "This resource can manage any Microsoft Graph API resource.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: docstrings.ResourceID(),
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},

			"url": schema.StringAttribute{
				MarkdownDescription: docstrings.Url("resource"),
				Required:            true,
			},

			"api_version": schema.StringAttribute{
				MarkdownDescription: docstrings.ApiVersion(),
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("v1.0", "beta"),
				},
				Default: stringdefault.StaticString("v1.0"),
			},

			"body": schema.DynamicAttribute{
				MarkdownDescription: docstrings.Body(),
				Optional:            true,
			},

			"ignore_missing_property": schema.BoolAttribute{
				MarkdownDescription: docstrings.IgnoreMissingProperty(),
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},

			"create_query_parameters": schema.MapAttribute{
				ElementType: types.ListType{
					ElemType: types.StringType,
				},
				Optional:            true,
				MarkdownDescription: "A mapping of query parameters to be sent with the create request.",
			},

			"update_query_parameters": schema.MapAttribute{
				ElementType: types.ListType{
					ElemType: types.StringType,
				},
				Optional:            true,
				MarkdownDescription: "A mapping of query parameters to be sent with the update request.",
			},

			"read_query_parameters": schema.MapAttribute{
				ElementType: types.ListType{
					ElemType: types.StringType,
				},
				Optional:            true,
				MarkdownDescription: "A mapping of query parameters to be sent with the read request.",
			},

			"delete_query_parameters": schema.MapAttribute{
				ElementType: types.ListType{
					ElemType: types.StringType,
				},
				Optional:            true,
				MarkdownDescription: "A mapping of query parameters to be sent with the delete request.",
			},

			"response_export_values": schema.MapAttribute{
				MarkdownDescription: docstrings.ResponseExportValues(),
				Optional:            true,
				ElementType:         types.StringType,
			},

			"retry": retry.Schema(ctx),

			"output": schema.DynamicAttribute{
				MarkdownDescription: docstrings.Output(),
				Computed:            true,
			},

			"update_method": schema.StringAttribute{
				MarkdownDescription: "The HTTP method to use for updating the resource. Allowed values are `PATCH` (default) and `PUT`.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("PATCH", "PUT"),
				},
			},

			"create_method": schema.StringAttribute{
				MarkdownDescription: "The HTTP method to use for creating the resource. Allowed values are `POST` (default) and `PUT`.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("POST", "PUT"),
				},
			},

			"resource_url": schema.StringAttribute{
				MarkdownDescription: "The full URL path to this resource instance.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},

		Blocks: map[string]schema.Block{
			"timeouts": timeouts.BlockAll(ctx),
		},
	}
}

func (r *MSGraphResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if v, ok := req.ProviderData.(*clients.Client); ok {
		r.client = v.MSGraphClient
	}
}

func (r *MSGraphResource) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	var plan *MSGraphResourceModel
	if response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...); response.Diagnostics.HasError() {
		return
	}

	var state *MSGraphResourceModel
	if response.Diagnostics.Append(request.State.Get(ctx, &state)...); response.Diagnostics.HasError() {
		return
	}

	if plan == nil || state == nil {
		return
	}

	if strings.Contains(plan.Url.ValueString(), "/$ref") {
		// A relationship is identified only by the object it references, so compare
		// object IDs rather than the `@odata.id` text: Microsoft Graph accepts
		// several equivalent URL forms, and `id` is populated even when `body` is
		// absent (imported or older state). Same reference means no replacement
		// (issue #91). `body` is left at its configured value because it is not
		// Computed; any remaining difference becomes an in-place update that Update
		// simply persists.
		planRefID := relationshipRefObjectID(plan.Body)
		stateRefID := state.Id.ValueString()
		if stateRefID == "" {
			stateRefID = relationshipRefObjectID(state.Body)
		}

		// An unknown `body` (references a not-yet-created object) can't be proven
		// to change the reference, so don't force replacement and cascade the
		// computed `id`/`resource_url` to unknown; Update reconciles it later.
		bodyUnknown := plan.Body.IsUnknown() || plan.Body.IsUnderlyingValueUnknown()
		sameReference := planRefID != "" && strings.EqualFold(planRefID, stateRefID)
		if !bodyUnknown && !sameReference && !dynamic.SemanticallyEqual(plan.Body, state.Body) {
			response.RequiresReplace.Append(path.Root("body"))
		}

		if !reflect.DeepEqual(plan.ResponseExportValues, state.ResponseExportValues) {
			response.RequiresReplace.Append(path.Root("response_export_values"))
		}

		if !reflect.DeepEqual(plan.ApiVersion, state.ApiVersion) {
			response.RequiresReplace.Append(path.Root("api_version"))
		}
	}
}

func (r *MSGraphResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var model *MSGraphResourceModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &model)...); resp.Diagnostics.HasError() {
		return
	}
	isRelationship := strings.HasSuffix(model.Url.ValueString(), "/$ref")

	createTimeout, diags := model.Timeouts.Create(ctx, 30*time.Minute)
	resp.Diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	var requestBody interface{}
	if err := unmarshalBody(model.Body, &requestBody); err != nil {
		resp.Diagnostics.AddError("Failed to unmarshal body", err.Error())
		return
	}

	options := clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.CreateQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}

	createMethod := "POST"
	if !model.CreateMethod.IsNull() {
		createMethod = model.CreateMethod.ValueString()
	}

	responseBody, location, err := r.client.Create(ctx, createMethod, model.Url.ValueString(), model.ApiVersion.ValueString(), requestBody, options)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create resource", err.Error())
		return
	}

	switch {
	case isRelationship: // extract the id from the response body
		if requestMap, ok := requestBody.(map[string]interface{}); ok {
			if idValue, ok := requestMap["@odata.id"]; ok {
				if idString, ok := idValue.(string); ok {
					uuidValue := utils.LastSegment(idString)
					model.Id = types.StringValue(uuidValue)
					// For $ref URLs, resource_url should be the collection URL without $ref + the ID
					baseUrl := strings.TrimSuffix(model.Url.ValueString(), "/$ref")
					model.ResourceUrl = types.StringValue(fmt.Sprintf("%s/%s", baseUrl, uuidValue))
				}
			}
		}
	case createMethod == "PUT":
		// PUT targets the resource URL directly (upsert), so the URL itself
		// identifies the resource and the response may omit a top-level `id`.
		putID := ""
		if responseMap, ok := responseBody.(map[string]interface{}); ok {
			if id, ok := responseMap["id"].(string); ok {
				putID = id
			}
		}
		if putID == "" {
			trimmed := strings.TrimRight(model.Url.ValueString(), "/")
			putID = trimmed[strings.LastIndex(trimmed, "/")+1:]
		}

		model.Id = types.StringValue(putID)
		model.ResourceUrl = model.Url
	default:
		responseId, err := resolveResourceID(responseBody, location)
		if err != nil {
			resp.Diagnostics.AddError("Failed to determine resource ID", err.Error())
			return
		}

		model.Id = types.StringValue(responseId)
		model.ResourceUrl = types.StringValue(fmt.Sprintf("%s/%s", model.Url.ValueString(), responseId))
	}

	// Wait for the resource to be available
	if err = consistency.WaitForUpdate(ctx, ResourceExistenceFunc(r.client, model, true)); err != nil {
		resp.Diagnostics.AddError("Error", fmt.Sprintf("waiting for creation of %s: %v", model.Url.ValueString(), err))
		return
	}

	if !isRelationship {
		options = clients.RequestOptions{
			QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
			RetryOptions: clients.CombineRetryOptions(
				clients.NewRetryOptionsForReadAfterCreate(),
				clients.NewRetryOptions(model.Retry),
			),
		}
		responseBody, err = r.client.Read(ctx, resourceItemUrl(model), model.ApiVersion.ValueString(), options)
		if err != nil {
			resp.Diagnostics.AddError("Failed to read resource", err.Error())
			return
		}

		// PUT upsert responses may omit a top-level `id` (e.g. 204 No Content), so
		// prefer the authoritative `id` returned by the read after create.
		if createMethod == "PUT" {
			if responseMap, ok := responseBody.(map[string]interface{}); ok {
				if id, ok := responseMap["id"].(string); ok && id != "" {
					model.Id = types.StringValue(id)
				}
			}
		}
	}

	model.Output = types.DynamicValue(buildOutputFromBody(responseBody, model.ResponseExportValues))

	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
	setResourceIdentity(ctx, resp.Identity, model, &resp.Diagnostics)
}

func (r *MSGraphResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var model, state *MSGraphResourceModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &model)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	// relationship updates are not supported
	if strings.HasSuffix(model.Url.ValueString(), "/$ref") {
		if model.Output.IsUnknown() {
			model.Output = types.DynamicNull()
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
		setResourceIdentity(ctx, resp.Identity, model, &resp.Diagnostics)
		return
	}

	updateTimeout, diags := model.Timeouts.Update(ctx, 30*time.Minute)
	resp.Diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	var requestBody interface{}
	if err := unmarshalBody(model.Body, &requestBody); err != nil {
		resp.Diagnostics.AddError("Failed to unmarshal body", err.Error())
		return
	}

	options := clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.UpdateQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}

	// default to PATCH
	updateMethod := "PATCH"
	if !model.UpdateMethod.IsNull() {
		updateMethod = model.UpdateMethod.ValueString()
	}
	if updateMethod == "PUT" {
		_, err := r.client.Action(ctx, "PUT", resourceItemUrl(model), model.ApiVersion.ValueString(), requestBody, options)
		if err != nil {
			resp.Diagnostics.AddError("Failed to update resource", err.Error())
			return
		}
	} else {
		var previousBody interface{}
		if err := unmarshalBody(state.Body, &previousBody); err != nil {
			resp.Diagnostics.AddError("Invalid body in prior state", fmt.Sprintf(`The state "body" is invalid: %s`, err.Error()))
			return
		}

		diffOption := utils.UpdateJsonOption{
			IgnoreCasing:          false,
			IgnoreMissingProperty: false,
			IgnoreNullProperty:    false,
		}
		patchBody := utils.DiffObject(previousBody, requestBody, diffOption)

		// If there's something to update, send PATCH
		if patchBody != nil {
			_, err := r.client.Update(ctx, resourceItemUrl(model), model.ApiVersion.ValueString(), patchBody, options)
			if err != nil {
				resp.Diagnostics.AddError("Failed to update resource", err.Error())
				return
			}
		} else {
			tflog.Info(ctx, "No changes detected in body, skipping update")
		}
	}

	// Wait for the resource to be available
	if err := consistency.WaitForUpdate(ctx, ResourceExistenceFunc(r.client, model, false)); err != nil {
		resp.Diagnostics.AddError("Error", fmt.Sprintf("waiting for update of %s: %v", model.Url.ValueString(), err))
		return
	}

	options = clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}
	responseBody, err := r.client.Read(ctx, resourceItemUrl(model), model.ApiVersion.ValueString(), options)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read resource", err.Error())
		return
	}
	model.Output = types.DynamicValue(buildOutputFromBody(responseBody, model.ResponseExportValues))
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
	setResourceIdentity(ctx, resp.Identity, model, &resp.Diagnostics)
}

func (r *MSGraphResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var model *MSGraphResourceModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &model)...); resp.Diagnostics.HasError() {
		return
	}
	isRelationship := strings.HasSuffix(model.Url.ValueString(), "/$ref")

	// Apply read timeout (default 5m if not configured)
	readTimeout, diags := model.Timeouts.Read(ctx, 5*time.Minute)
	resp.Diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	if model.ApiVersion.ValueString() == "" {
		model.ApiVersion = types.StringValue("v1.0")
	}

	state := model
	if isRelationship {
		// Check if the resource exists in the collection
		collectionUrl := baseCollectionUrl(model.Url.ValueString())
		options := clients.RequestOptions{
			QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
			RetryOptions:    clients.NewRetryOptions(model.Retry),
		}
		referenceIds, err := r.client.ListRefIDs(ctx, collectionUrl, model.ApiVersion.ValueString(), options)
		if err != nil {
			if utils.ResponseErrorWasNotFound(err) {
				tflog.Info(ctx, fmt.Sprintf("Collection %q not found - removing from state", collectionUrl))
				setResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
				resp.State.RemoveResource(ctx)
				return
			}
			resp.Diagnostics.AddError("Failed to read collection", err.Error())
			return
		}
		found := containsRefID(referenceIds, model.Id.ValueString())
		if !found {
			tflog.Info(ctx, fmt.Sprintf("Resource %q not found in collection %q - removing from state", model.Id.ValueString(), collectionUrl))
			setResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
			resp.State.RemoveResource(ctx)
			return
		}

		var bodyToSet map[string]interface{}
		if v, _ := req.Private.GetKey(ctx, FlagMoveState); v != nil && string(v) == "true" {
			bodyToSet = map[string]interface{}{
				"@odata.id": fmt.Sprintf("%s/%s/directoryObjects/%s", r.client.GraphBaseUrl(), model.ApiVersion.ValueString(), model.Id.ValueString()),
			}
			resp.Diagnostics.Append(resp.Private.SetKey(ctx, FlagMoveState, []byte("false"))...)
		} else if !model.Body.IsNull() {
			requestBody := make(map[string]interface{})
			if err := unmarshalBody(model.Body, &requestBody); err == nil {
				if val, ok := requestBody["@odata.id"]; ok && val == nil {
					requestBody["@odata.id"] = fmt.Sprintf("%s/%s/directoryObjects/%s", r.client.GraphBaseUrl(), model.ApiVersion.ValueString(), model.Id.ValueString())
					bodyToSet = requestBody
				}
			}
		}

		if bodyToSet != nil {
			data, err := json.Marshal(bodyToSet)
			if err != nil {
				resp.Diagnostics.AddError("Invalid body", err.Error())
				return
			}
			payload, err := dynamic.FromJSONImplied(data)
			if err != nil {
				resp.Diagnostics.AddError("Invalid payload", err.Error())
				return
			}
			state.Body = payload
		}

		state.Output = types.DynamicNull()
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		setResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
		return
	}

	options := clients.NewRequestOptions(nil, AsMapOfLists(model.ReadQueryParameters))
	responseBody, err := r.client.Read(ctx, resourceItemUrl(model), model.ApiVersion.ValueString(), options)
	if err != nil {
		if utils.ResponseErrorWasNotFound(err) {
			tflog.Info(ctx, fmt.Sprintf("Error reading %q - removing from state", model.Id.ValueString()))
			setResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read data source", err.Error())
		return
	}
	state.Output = types.DynamicValue(buildOutputFromBody(responseBody, model.ResponseExportValues))

	if v, _ := req.Private.GetKey(ctx, FlagMoveState); v != nil && string(v) == "true" {
		data, err := json.Marshal(responseBody)
		if err != nil {
			resp.Diagnostics.AddError("Invalid body", err.Error())
			return
		}
		payload, err := dynamic.FromJSONImplied(data)
		if err != nil {
			resp.Diagnostics.AddError("Invalid payload", err.Error())
			return
		}
		state.Body = payload
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, FlagMoveState, []byte("false"))...)
	} else if !model.Body.IsNull() {
		requestBody := make(map[string]interface{})
		if err := unmarshalBody(model.Body, &requestBody); err != nil {
			resp.Diagnostics.AddError("Invalid body", fmt.Sprintf(`The argument "body" is invalid: %s`, err.Error()))
			return
		}

		option := utils.UpdateJsonOption{
			IgnoreCasing:          false,
			IgnoreMissingProperty: model.IgnoreMissingProperty.ValueBool(),
			IgnoreNullProperty:    false,
		}
		body := utils.UpdateObject(requestBody, responseBody, option)

		data, err := json.Marshal(body)
		if err != nil {
			resp.Diagnostics.AddError("Invalid body", err.Error())
			return
		}
		payload, err := dynamic.FromJSON(data, model.Body.UnderlyingValue().Type(ctx))
		if err != nil {
			tflog.Warn(ctx, fmt.Sprintf("Failed to parse payload: %s", err.Error()))
			payload, err = dynamic.FromJSONImplied(data)
			if err != nil {
				resp.Diagnostics.AddError("Invalid payload", err.Error())
				return
			}
		}
		state.Body = payload
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	setResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
}

func (r *MSGraphResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var model *MSGraphResourceModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &model)...); resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := model.Timeouts.Delete(ctx, 30*time.Minute)
	resp.Diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	var itemUrl string
	if strings.HasSuffix(model.Url.ValueString(), "/$ref") {
		itemUrl = strings.ReplaceAll(model.Url.ValueString(), "/$ref", fmt.Sprintf("/%s/$ref", model.Id.ValueString()))
	} else {
		itemUrl = resourceItemUrl(model)
	}

	options := clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.DeleteQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}
	err := r.client.Delete(ctx, itemUrl, model.ApiVersion.ValueString(), options)
	if err != nil {
		resp.Diagnostics.AddError("Failed to delete resource", err.Error())
		return
	}

	// Wait for deletion to complete
	if err = consistency.WaitForDeletion(ctx, ResourceExistenceFunc(r.client, model, false)); err != nil {
		resp.Diagnostics.AddError("Error waiting for deletion", err.Error())
	}
}

func ResourceExistenceFunc(client *clients.MSGraphClient, model *MSGraphResourceModel, readAfterCreate bool) consistency.ChangeFunc {
	return func(ctx context.Context) (*bool, error) {
		if model == nil {
			return nil, fmt.Errorf("model is nil")
		}
		if client == nil {
			return nil, fmt.Errorf("client is nil")
		}
		if model.Id.ValueString() == "" {
			return nil, fmt.Errorf("resource ID is empty")
		}
		if model.Url.ValueString() == "" {
			return nil, fmt.Errorf("resource URL is empty")
		}

		retryOptions := clients.NewRetryOptions(model.Retry)
		if readAfterCreate {
			retryOptions = clients.CombineRetryOptions(
				clients.NewRetryOptionsForReadAfterCreate(),
				retryOptions,
			)
		}

		if strings.HasSuffix(model.Url.ValueString(), "/$ref") {
			collectionUrl := baseCollectionUrl(model.Url.ValueString())
			options := clients.RequestOptions{
				QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
				RetryOptions:    retryOptions,
			}
			referenceIds, err := client.ListRefIDs(ctx, collectionUrl, model.ApiVersion.ValueString(), options)
			if err != nil {
				if utils.ResponseErrorWasNotFound(err) {
					b := false
					return &b, nil
				}
				return nil, err
			}
			found := containsRefID(referenceIds, model.Id.ValueString())
			return &found, nil
		}

		options := clients.RequestOptions{
			QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
			RetryOptions:    retryOptions,
		}
		itemUrl := resourceItemUrl(model)
		_, err := client.Read(ctx, itemUrl, model.ApiVersion.ValueString(), options)
		if err != nil {
			if utils.ResponseErrorWasNotFound(err) {
				b := false
				return &b, nil
			}
			return nil, err
		}
		b := true
		return &b, nil
	}
}

func (r *MSGraphResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var id, urlValue string
	apiVersion := "v1.0"
	var importProperties []string

	switch {
	case req.ID != "":
		parsedUrl, err := url.Parse(req.ID)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse URL", err.Error())
			return
		}
		if parsedUrl.Query().Get("api-version") != "" {
			apiVersion = parsedUrl.Query().Get("api-version")
		}

		if strings.HasSuffix(parsedUrl.Path, "/$ref") {
			reqIdWithoutRef := strings.TrimSuffix(parsedUrl.Path, "/$ref")
			lastIndex := strings.LastIndex(reqIdWithoutRef, "/")
			if lastIndex == -1 {
				resp.Diagnostics.AddError(
					"Invalid Import ID",
					fmt.Sprintf("The import ID must be in the format 'url/id' or 'url/id/$ref'. For example: 'identity/conditionalAccess/policies/{policy-id}'. Got: %s", req.ID),
				)
				return
			}
			id = reqIdWithoutRef[lastIndex+1:]
			urlValue = reqIdWithoutRef[0:lastIndex]
			urlValue = strings.TrimPrefix(urlValue, "/")
			urlValue = fmt.Sprintf("%s/$ref", urlValue)
		} else {
			lastIndex := strings.LastIndex(parsedUrl.Path, "/")
			if lastIndex == -1 {
				resp.Diagnostics.AddError(
					"Invalid Import ID",
					fmt.Sprintf("The import ID must be in the format 'url/id'. For example: 'identity/conditionalAccess/policies/{policy-id}'. Got: %s", req.ID),
				)
				return
			}
			id = parsedUrl.Path[lastIndex+1:]
			urlValue = strings.TrimPrefix(parsedUrl.Path[0:lastIndex], "/")
		}
	case req.Identity != nil:
		var identity MSGraphResourceIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}

		id = strings.TrimSpace(identity.Id.ValueString())
		if id == "" {
			resp.Diagnostics.AddError(
				"Invalid Import Identity",
				"The identity 'id' attribute must be a non-empty string.",
			)
			return
		}

		urlValue = strings.TrimRight(strings.TrimSpace(identity.Url.ValueString()), "/")
		if strings.Trim(urlValue, "/") == "" {
			resp.Diagnostics.AddError(
				"Invalid Import Identity",
				"The identity 'url' attribute must be a non-empty string.",
			)
			return
		}

		if v := identity.ApiVersion.ValueString(); v != "" {
			apiVersion = v
			if apiVersion != "v1.0" && apiVersion != "beta" {
				resp.Diagnostics.AddError(
					"Invalid API Version",
					fmt.Sprintf("The identity 'api_version' must be 'v1.0' or 'beta'. Got: %s", apiVersion),
				)
				return
			}
		}

		if !identity.ImportProperties.IsNull() && !identity.ImportProperties.IsUnknown() {
			resp.Diagnostics.Append(identity.ImportProperties.ElementsAs(ctx, &importProperties, false)...)
			if resp.Diagnostics.HasError() {
				return
			}
			for _, prop := range importProperties {
				trimmed := strings.Trim(strings.TrimSpace(prop), "/")
				for _, part := range strings.Split(trimmed, "/") {
					if strings.TrimSpace(part) == "" {
						resp.Diagnostics.AddError(
							"Invalid Import Properties",
							fmt.Sprintf("The identity 'import_properties' attribute must not contain empty strings or empty path segments. Got: %q", prop),
						)
						return
					}
				}
			}
		}
	default:
		resp.Diagnostics.AddError(
			"Missing Import Identifier or Identity",
			"Either an import ID or a resource identity must be provided.",
		)
		return
	}

	// Construct the resource_url based on the URL pattern
	var resourceUrl string
	switch {
	case strings.HasSuffix(urlValue, "/$ref"):
		// For $ref URLs, resource_url should be the collection URL without $ref + the ID
		baseUrl := strings.TrimSuffix(urlValue, "/$ref")
		resourceUrl = fmt.Sprintf("%s/%s", baseUrl, id)
	case strings.HasSuffix(urlValue, "/"+id):
		resourceUrl = urlValue
	default:
		// For regular URLs, resource_url is url + ID
		resourceUrl = fmt.Sprintf("%s/%s", urlValue, id)
	}

	model := &MSGraphResourceModel{
		Id:                    types.StringValue(id),
		ResourceUrl:           types.StringValue(resourceUrl),
		Url:                   types.StringValue(urlValue),
		ApiVersion:            types.StringValue(apiVersion),
		IgnoreMissingProperty: types.BoolValue(true),
		CreateQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
		UpdateQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
		ReadQueryParameters:   types.MapNull(types.ListType{ElemType: types.StringType}),
		DeleteQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
		Retry:                 retry.NewValueNull(),
		Timeouts: timeouts.Value{
			Object: types.ObjectNull(map[string]attr.Type{
				"create": types.StringType,
				"update": types.StringType,
				"read":   types.StringType,
				"delete": types.StringType,
			}),
		},
	}

	if len(importProperties) > 0 {
		bodyTemplate := expandImportProperties(importProperties)
		data, err := json.Marshal(bodyTemplate)
		if err != nil {
			resp.Diagnostics.AddError("Failed to marshal import properties", err.Error())
			return
		}
		payload, err := dynamic.FromJSONImplied(data)
		if err != nil {
			resp.Diagnostics.AddError("Failed to build body from import properties", err.Error())
			return
		}
		model.Body = payload
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
	setResourceIdentity(ctx, resp.Identity, model, &resp.Diagnostics)
}

func setResourceIdentity(ctx context.Context, respIdentity *tfsdk.ResourceIdentity, model *MSGraphResourceModel, diags *diag.Diagnostics) {
	if respIdentity == nil || model == nil {
		return
	}
	identity := MSGraphResourceIdentityModel{
		Id:               types.StringValue(model.Id.ValueString()),
		Url:              types.StringValue(strings.Trim(strings.TrimSpace(model.Url.ValueString()), "/")),
		ApiVersion:       types.StringNull(),
		ImportProperties: types.ListNull(types.StringType),
	}
	diags.Append(respIdentity.Set(ctx, &identity)...)
}

// expandImportProperties converts slash-separated property paths into a nested
// map with nil leaf values so Read can populate them from Microsoft Graph.
// When a parent and child path overlap, the parent nil selection is preserved.
func expandImportProperties(importProperties []string) map[string]interface{} {
	result := make(map[string]interface{})
	for _, prop := range importProperties {
		prop = strings.Trim(strings.TrimSpace(prop), "/")
		parts := strings.Split(prop, "/")
		target := result
		coveredByParent := false
		for i := 0; i < len(parts)-1; i++ {
			part := parts[i]
			val, keyExists := target[part]
			if keyExists && val == nil {
				coveredByParent = true
				break
			}
			next, isMap := val.(map[string]interface{})
			if !isMap {
				next = make(map[string]interface{})
				target[part] = next
			}
			target = next
		}
		if !coveredByParent {
			target[parts[len(parts)-1]] = nil
		}
	}
	return result
}

// containsRefID reports whether id is present in referenceIds, comparing
// case-insensitively to tolerate GUID casing differences returned by Microsoft
// Graph, consistent with reconcileReferenceIdOrder.
func containsRefID(referenceIds []string, id string) bool {
	for _, refID := range referenceIds {
		if strings.EqualFold(refID, id) {
			return true
		}
	}
	return false
}

// relationshipRefObjectID extracts the referenced object ID from a relationship
// ($ref) body. A relationship body has the shape { "@odata.id": "<url>/<id>" }
// and the trailing path segment is the object ID. Equivalent forms such as
// ".../directoryObjects/{id}" and ".../users/{id}" therefore yield the same ID.
// The segment is taken exactly as Create does when deriving `id`, so both agree
// on what a given `@odata.id` refers to.
// Returns "" when the body is null/unknown or has no usable @odata.id.
func relationshipRefObjectID(body types.Dynamic) string {
	if body.IsNull() || body.IsUnknown() || body.IsUnderlyingValueNull() || body.IsUnderlyingValueUnknown() {
		return ""
	}
	requestBody := make(map[string]interface{})
	if err := unmarshalBody(body, &requestBody); err != nil {
		return ""
	}
	odataID, ok := requestBody["@odata.id"].(string)
	if !ok || odataID == "" {
		return ""
	}
	return utils.LastSegment(odataID)
}

func buildOutputFromBody(body interface{}, paths map[string]string) attr.Value {
	var output interface{}
	output = make(map[string]interface{})
	for pathKey, path := range paths {
		part := utils.ExtractObjectJMES(body, pathKey, path)
		if part == nil {
			continue
		}
		output = utils.MergeObject(output, part)
	}
	data, err := json.Marshal(output)
	if err != nil {
		return nil
	}
	out, err := dynamic.FromJSONImplied(data)
	if err != nil {
		return nil
	}
	return out
}

// resolveResourceID returns the created resource ID: the response body's top-level
// `id` when present, otherwise the last path segment of the `Location` header (for
// APIs keyed by a non-`id` field).
func resolveResourceID(responseBody interface{}, location string) (string, error) {
	if responseMap, ok := responseBody.(map[string]interface{}); ok {
		if id, ok := responseMap["id"].(string); ok && id != "" {
			return id, nil
		}
	}

	if parsed, err := url.Parse(location); err == nil {
		if trimmed := strings.TrimRight(parsed.Path, "/"); trimmed != "" {
			if id := trimmed[strings.LastIndex(trimmed, "/")+1:]; id != "" {
				return id, nil
			}
		}
	}

	return "", errors.New("unable to determine the resource ID: the create response contained no top-level `id` field and no usable `Location` header")
}

// resourceItemUrl returns the URL that identifies the resource instance. It uses
// the computed `resource_url` when available, falling back to `url/id` for state
// created before `resource_url` was introduced.
func resourceItemUrl(model *MSGraphResourceModel) string {
	if resourceUrl := model.ResourceUrl.ValueString(); resourceUrl != "" {
		return resourceUrl
	}
	return fmt.Sprintf("%s/%s", model.Url.ValueString(), model.Id.ValueString())
}

func (r *MSGraphResource) MoveState(ctx context.Context) []resource.StateMover {
	return []resource.StateMover{
		{
			SourceSchema: &schema.Schema{
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Computed: true,
					},
				},
			},
			StateMover: func(ctx context.Context, request resource.MoveStateRequest, response *resource.MoveStateResponse) {
				if !strings.HasPrefix(request.SourceTypeName, "azuread") {
					response.Diagnostics.AddError("Invalid source type", "The `msgraph_resource` resource can only be moved from an `azuread` resource")
					return
				}

				if request.SourceState == nil {
					response.Diagnostics.AddError("Invalid source state", "The source state is nil")
					return
				}

				requestID := ""
				if response.Diagnostics.Append(request.SourceState.GetAttribute(ctx, path.Root("id"), &requestID)...); response.Diagnostics.HasError() {
					return
				}
				if requestID == "" {
					response.Diagnostics.AddError("Invalid source state", "The source state does not contain an id")
					return
				}

				var urlValue, idValue string
				switch request.SourceTypeName {
				case "azuread_group_member":
					// requestID: 000000/member/000000
					ids := strings.Split(requestID, "/member/")
					if len(ids) != 2 {
						response.Diagnostics.AddError("Invalid source ID", fmt.Sprintf("The source ID %q is not in the expected format for an azuread_group_member resource", requestID))
						return
					}
					urlValue = fmt.Sprintf("/groups/%s/members/$ref", ids[0])
					idValue = ids[1]
				case "azuread_administrative_unit_member",
					"azuread_application_owner",
					"azuread_directory_role_member",
					"azuread_service_principal_claims_mapping_policy_assignment":
					parts := strings.Split(requestID, "/")
					if len(parts) < 2 {
						response.Diagnostics.AddError("Invalid source ID", fmt.Sprintf("The source ID %q is not in the expected format for an %s resource", requestID, request.SourceTypeName))
						return
					}

					idValue = parts[len(parts)-1]
					urlValue = fmt.Sprintf("%s/$ref", strings.Join(parts[:len(parts)-1], "/"))
				default:
					lastIndex := strings.LastIndex(requestID, "/")
					if lastIndex == -1 {
						response.Diagnostics.AddError("Invalid source ID", fmt.Sprintf("The source ID %q does not contain a path separator '/'", requestID))
						return
					}
					urlValue = requestID[:lastIndex]
					if !strings.HasPrefix(urlValue, "/") {
						urlValue = "/" + urlValue
					}
					idValue = requestID[lastIndex+1:]
				}

				// For $ref URLs, resource_url should be the collection URL without $ref + the ID
				baseUrl := strings.TrimSuffix(urlValue, "/$ref")
				resourceUrl := fmt.Sprintf("%s/%s", baseUrl, idValue)

				state := MSGraphResourceModel{
					Id:                    types.StringValue(idValue),
					Url:                   types.StringValue(urlValue),
					ApiVersion:            types.StringValue("v1.0"),
					ResourceUrl:           types.StringValue(resourceUrl),
					IgnoreMissingProperty: types.BoolValue(true),
					CreateQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
					UpdateQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
					ReadQueryParameters:   types.MapNull(types.ListType{ElemType: types.StringType}),
					DeleteQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
					Retry:                 retry.NewValueNull(),
					Timeouts: timeouts.Value{
						Object: types.ObjectNull(map[string]attr.Type{
							"create": types.StringType,
							"read":   types.StringType,
							"update": types.StringType,
							"delete": types.StringType,
						}),
					},
				}

				response.Diagnostics.Append(response.TargetPrivate.SetKey(ctx, FlagMoveState, []byte("true"))...)
				response.Diagnostics.Append(response.TargetState.Set(ctx, &state)...)
				setResourceIdentity(ctx, response.TargetIdentity, &state, &response.Diagnostics)
			},
		},
	}
}
