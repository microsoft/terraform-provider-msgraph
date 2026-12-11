package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ resource.Resource                     = &MSGraphUpdateResource{}
	_ resource.ResourceWithConfigValidators = &MSGraphUpdateResource{}
	_ resource.ResourceWithModifyPlan       = &MSGraphUpdateResource{}
	_ resource.ResourceWithImportState      = &MSGraphUpdateResource{}
	_ resource.ResourceWithIdentity         = &MSGraphUpdateResource{}
)

func NewMSGraphUpdateResource() resource.Resource {
	return &MSGraphUpdateResource{}
}

// MSGraphUpdateResource defines the resource implementation.
type MSGraphUpdateResource struct {
	client *clients.MSGraphClient
}

func (r *MSGraphUpdateResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{}
}

// MSGraphUpdateResourceModel describes the resource data model.
type MSGraphUpdateResourceModel struct {
	Id                    types.String      `tfsdk:"id"`
	UpdateMethod          types.String      `tfsdk:"update_method"`
	ApiVersion            types.String      `tfsdk:"api_version"`
	Url                   types.String      `tfsdk:"url"`
	Body                  types.Dynamic     `tfsdk:"body"`
	IgnoreMissingProperty types.Bool        `tfsdk:"ignore_missing_property"`
	UpdateQueryParameters types.Map         `tfsdk:"update_query_parameters"`
	ReadQueryParameters   types.Map         `tfsdk:"read_query_parameters"`
	ResponseExportValues  map[string]string `tfsdk:"response_export_values"`
	Retry                 retry.Value       `tfsdk:"retry"`
	Output                types.Dynamic     `tfsdk:"output"`
	Timeouts              timeouts.Value    `tfsdk:"timeouts"`
}

type MSGraphUpdateResourceIdentityModel struct {
	Url        types.String `tfsdk:"url"`
	ApiVersion types.String `tfsdk:"api_version"`
	Body       types.String `tfsdk:"body"`
}

func (r *MSGraphUpdateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_update_resource"
}

func (r *MSGraphUpdateResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"url": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "The item URL of the Microsoft Graph resource (e.g., `applications/{id}`).",
			},
			"api_version": identityschema.StringAttribute{
				OptionalForImport: true,
				Description:       "The API version of the Microsoft Graph resource (`v1.0` or `beta`). Defaults to `v1.0`.",
			},
			"body": identityschema.StringAttribute{
				OptionalForImport: true,
				Description:       "A JSON-encoded object of properties to import into `body` in state (e.g., `jsonencode({ displayName = null })`). Use `null` to populate values from Microsoft Graph, or provide initial values for write-only properties.",
			},
		},
	}
}

func (r *MSGraphUpdateResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "This resource can manage a subset of any existing Microsoft Graph resource's properties.\n\n" +
			"-> **Note** This resource is used to add or modify properties on an existing resource. When `msgraph_update_resource` is deleted, no operation will be performed, and these properties will stay unchanged. If you want to restore the modified properties to some values, you must apply the restored properties before deleting.",
		Description: "This resource can manage a subset of any existing Microsoft Graph resource's properties.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: docstrings.ResourceID(),
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},

			"url": schema.StringAttribute{
				MarkdownDescription: docstrings.Url("update_resource"),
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

			"update_method": schema.StringAttribute{
				MarkdownDescription: "The HTTP method to use for updating the resource. Can be `PATCH` or `PUT`. Defaults to `PATCH`.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("PATCH", "PUT"),
				},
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
		},

		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

func (r *MSGraphUpdateResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if v, ok := req.ProviderData.(*clients.Client); ok {
		r.client = v.MSGraphClient
	}
}

func (r *MSGraphUpdateResource) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	var plan *MSGraphUpdateResourceModel
	if response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...); response.Diagnostics.HasError() {
		return
	}

	var state *MSGraphUpdateResourceModel
	if response.Diagnostics.Append(request.State.Get(ctx, &state)...); response.Diagnostics.HasError() {
		return
	}
}

func (r *MSGraphUpdateResource) CreateUpdate(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, respIdentity *tfsdk.ResourceIdentity, diagnostics *diag.Diagnostics, isCreate bool) {
	var model MSGraphUpdateResourceModel
	var stateModel *MSGraphUpdateResourceModel
	diagnostics.Append(plan.Get(ctx, &model)...)
	diagnostics.Append(state.Get(ctx, &stateModel)...)
	if diagnostics.HasError() {
		return
	}

	var writeTimeout time.Duration
	var diags diag.Diagnostics
	if isCreate {
		writeTimeout, diags = model.Timeouts.Create(ctx, 30*time.Minute)
	} else {
		writeTimeout, diags = model.Timeouts.Update(ctx, 30*time.Minute)
	}
	diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	data, err := dynamic.ToJSON(model.Body)
	if err != nil {
		diagnostics.AddError("Failed to marshal body", err.Error())
		return
	}
	var requestBody interface{}
	if err = json.Unmarshal(data, &requestBody); err != nil {
		diagnostics.AddError("Failed to unmarshal body", err.Error())
		return
	}

	options := clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.UpdateQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}

	updateMethod := "PATCH"
	if !model.UpdateMethod.IsNull() && model.UpdateMethod.ValueString() != "" {
		updateMethod = model.UpdateMethod.ValueString()
	}
	if updateMethod == "PUT" {
		readOptions := clients.RequestOptions{
			QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
			RetryOptions:    clients.NewRetryOptions(model.Retry),
		}
		existingBody, err := r.client.Read(ctx, model.Url.ValueString(), model.ApiVersion.ValueString(), readOptions)
		if err != nil {
			diagnostics.AddError("Failed to read existing resource for PUT update", err.Error())
			return
		}

		requestBody = utils.MergeObject(existingBody, requestBody)
	}

	_, err = r.client.Action(ctx, updateMethod, model.Url.ValueString(), model.ApiVersion.ValueString(), requestBody, options)
	if err != nil {
		diagnostics.AddError("Failed to create resource", err.Error())
		return
	}

	readRetryOptions := clients.NewRetryOptions(model.Retry)
	if isCreate {
		readRetryOptions = clients.CombineRetryOptions(
			clients.NewRetryOptionsForReadAfterCreate(),
			readRetryOptions,
		)
	}
	options = clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
		RetryOptions:    readRetryOptions,
	}
	responseBody, err := r.client.Read(ctx, model.Url.ValueString(), model.ApiVersion.ValueString(), options)
	if err != nil {
		diagnostics.AddError("Failed to read data source", err.Error())
		return
	}
	model.Output = types.DynamicValue(buildOutputFromBody(responseBody, model.ResponseExportValues))
	model.Id = types.StringValue(utils.LastSegment(model.Url.ValueString()))
	diagnostics.Append(state.Set(ctx, &model)...)
	setUpdateResourceIdentity(ctx, respIdentity, &model, diagnostics)
}

func (r *MSGraphUpdateResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	r.CreateUpdate(ctx, request.Plan, &response.State, response.Identity, &response.Diagnostics, true)
}

func (r *MSGraphUpdateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.CreateUpdate(ctx, req.Plan, &resp.State, resp.Identity, &resp.Diagnostics, false)
}

func (r *MSGraphUpdateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var model *MSGraphUpdateResourceModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &model)...); resp.Diagnostics.HasError() {
		return
	}

	// Apply read timeout (default 5m)
	readTimeout, diags := model.Timeouts.Read(ctx, 5*time.Minute)
	resp.Diagnostics.Append(diags...)
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	if model.ApiVersion.ValueString() == "" {
		model.ApiVersion = types.StringValue("v1.0")
	}

	options := clients.RequestOptions{
		QueryParameters: clients.NewQueryParameters(AsMapOfLists(model.ReadQueryParameters)),
		RetryOptions:    clients.NewRetryOptions(model.Retry),
	}
	responseBody, err := r.client.Read(ctx, model.Url.ValueString(), model.ApiVersion.ValueString(), options)
	if err != nil {
		if utils.ResponseErrorWasNotFound(err) {
			tflog.Info(ctx, fmt.Sprintf("Error reading %q - removing from state", model.Id.ValueString()))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read data source", err.Error())
		return
	}

	state := model
	state.Output = types.DynamicValue(buildOutputFromBody(responseBody, model.ResponseExportValues))

	if !model.Body.IsNull() {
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
	setUpdateResourceIdentity(ctx, resp.Identity, state, &resp.Diagnostics)
}

func (r *MSGraphUpdateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}

func (r *MSGraphUpdateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var urlValue string
	apiVersion := "v1.0"
	importBody := types.DynamicNull()

	switch {
	case req.ID != "":
		parsedUrl, err := url.Parse(req.ID)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse URL", err.Error())
			return
		}

		urlValue = strings.Trim(strings.TrimSpace(parsedUrl.Path), "/")
		if urlValue == "" {
			resp.Diagnostics.AddError(
				"Invalid Import ID",
				fmt.Sprintf("The import ID must be a non-empty item URL (e.g., 'applications/{id}'). Got: %s", req.ID),
			)
			return
		}

		if v := parsedUrl.Query().Get("api-version"); v != "" {
			apiVersion = v
			if apiVersion != "v1.0" && apiVersion != "beta" {
				resp.Diagnostics.AddError(
					"Invalid API Version",
					fmt.Sprintf("The 'api-version' query parameter must be 'v1.0' or 'beta'. Got: %s", apiVersion),
				)
				return
			}
		}
	case req.Identity != nil:
		var identity MSGraphUpdateResourceIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}

		urlValue = strings.Trim(strings.TrimSpace(identity.Url.ValueString()), "/")
		if urlValue == "" {
			resp.Diagnostics.AddError(
				"Invalid Import Identity",
				"The identity 'url' attribute must be a non-empty string.",
			)
			return
		}

		if v := strings.TrimSpace(identity.ApiVersion.ValueString()); v != "" {
			apiVersion = v
			if apiVersion != "v1.0" && apiVersion != "beta" {
				resp.Diagnostics.AddError(
					"Invalid API Version",
					fmt.Sprintf("The identity 'api_version' must be 'v1.0' or 'beta'. Got: %s", apiVersion),
				)
				return
			}
		}

		if raw := strings.TrimSpace(identity.Body.ValueString()); raw != "" {
			var bodyMap map[string]interface{}
			if err := json.Unmarshal([]byte(raw), &bodyMap); err != nil {
				resp.Diagnostics.AddError(
					"Invalid Import Body",
					fmt.Sprintf("The identity 'body' attribute must be a valid JSON object: %s", err.Error()),
				)
				return
			}
			if len(bodyMap) > 0 {
				payload, err := dynamic.FromJSONImplied([]byte(raw))
				if err != nil {
					resp.Diagnostics.AddError("Failed to build body from identity", err.Error())
					return
				}
				importBody = payload
			}
		}
	default:
		resp.Diagnostics.AddError(
			"Missing Import Identifier or Identity",
			"Either an import ID or a resource identity must be provided.",
		)
		return
	}

	model := &MSGraphUpdateResourceModel{
		Id:                    types.StringValue(utils.LastSegment(urlValue)),
		Url:                   types.StringValue(urlValue),
		ApiVersion:            types.StringValue(apiVersion),
		UpdateMethod:          types.StringNull(),
		Body:                  importBody,
		IgnoreMissingProperty: types.BoolValue(true),
		UpdateQueryParameters: types.MapNull(types.ListType{ElemType: types.StringType}),
		ReadQueryParameters:   types.MapNull(types.ListType{ElemType: types.StringType}),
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

	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
	setUpdateResourceIdentity(ctx, resp.Identity, model, &resp.Diagnostics)
}

func setUpdateResourceIdentity(ctx context.Context, respIdentity *tfsdk.ResourceIdentity, model *MSGraphUpdateResourceModel, diags *diag.Diagnostics) {
	if respIdentity == nil || model == nil {
		return
	}
	identity := MSGraphUpdateResourceIdentityModel{
		Url:        types.StringValue(strings.Trim(strings.TrimSpace(model.Url.ValueString()), "/")),
		ApiVersion: types.StringNull(),
		Body:       types.StringNull(),
	}
	diags.Append(respIdentity.Set(ctx, &identity)...)
}
