package provider

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The functions the official cPanel specification marks as read-only,
// extracted from api-index.json of pyxl-dev/o2switch-cli (MIT).
//
//go:embed uapi_readonly_functions.txt
var uapiReadOnlyFunctions string

var (
	uapiNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

	// Same rule as o2switch-cli.
	uapiDestructivePattern = regexp.MustCompile(
		`(?i)(delete|remove|revoke|terminate|kill|uninstall|purge|disable|suspend|reset|restore|unset|drop|destroy|wipe|trash|empty|clear)`,
	)

	_ datasource.DataSourceWithConfigure  = &uapiCallDataSource{}
	_ resource.ResourceWithConfigure      = &uapiCallResource{}
	_ resource.ResourceWithValidateConfig = &uapiCallResource{}
)

func uapiFunctionIsReadOnly(module, function string) bool {
	return slices.Contains(strings.Fields(uapiReadOnlyFunctions), module+"::"+function) ||
		(module == moduleSSHWhitelist && function == "list")
}

// checkUAPIReserved refuses functions whose dedicated resource adds safety checks.
func checkUAPIReserved(module, function string) error {
	dedicated := map[string]string{
		"DNS::mass_edit_zone":        "o2switch_dns_record",
		"Tokens::create_full_access": "o2switch_api_token",
		"Tokens::rename":             "o2switch_api_token",
		"Tokens::revoke":             "o2switch_api_token",
	}
	if name, found := dedicated[module+"::"+function]; found {
		return fmt.Errorf("%s::%s is managed by %s", module, function, name)
	}

	return nil
}

func uapiNameValidators() []validator.String {
	return []validator.String{
		stringvalidator.RegexMatches(uapiNamePattern, "must contain only letters, digits and underscores"),
	}
}

func NewUAPICallDataSource() datasource.DataSource {
	return &uapiCallDataSource{}
}

type uapiCallDataSource struct {
	uapiDataSource
}

type uapiCallDataSourceModel struct {
	Module     types.String `tfsdk:"module"`
	Function   types.String `tfsdk:"function"`
	Parameters types.Map    `tfsdk:"parameters"`
	Result     types.String `tfsdk:"result"`
}

func (d *uapiCallDataSource) Metadata(
	_ context.Context,
	req datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_uapi_call"
}

func (d *uapiCallDataSource) Schema(
	_ context.Context,
	_ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	resp.Schema = dsschema.Schema{
		MarkdownDescription: "Calls any read-only function of the [cPanel UAPI](https://api.docs.cpanel.net). " +
			"Functions that the cPanel specification does not mark as read-only are refused.",
		Attributes: map[string]dsschema.Attribute{
			"module": dsschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The UAPI module, for example `Quota`.",
				Validators:          uapiNameValidators(),
			},
			"function": dsschema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The UAPI function, for example `get_quota_info`.",
				Validators:          uapiNameValidators(),
			},
			"parameters": dsschema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The function parameters.",
			},
			"result": dsschema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The `data` field of the response in JSON. Read it with `jsondecode`.",
			},
		},
	}
}

func (d *uapiCallDataSource) Read(
	ctx context.Context,
	req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var config uapiCallDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	parameters := stringMap(ctx, config.Parameters, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	module, function := config.Module.ValueString(), config.Function.ValueString()
	if !uapiFunctionIsReadOnly(module, function) {
		resp.Diagnostics.AddError(
			"Function is not read-only",
			fmt.Sprintf("%s::%s is unknown or can change the account. Use the o2switch_uapi_call resource instead.", module, function),
		)
		return
	}
	result, err := callUAPI[json.RawMessage](ctx, d.client, http.MethodPost, module, function, parameters)
	if err != nil {
		resp.Diagnostics.AddError("UAPI call failed", err.Error())
		return
	}
	config.Result = types.StringValue(string(result))
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func NewUAPICallResource() resource.Resource {
	return &uapiCallResource{}
}

type uapiCallResource struct {
	uapiResource
}

type uapiCallResourceModel struct {
	Module              types.String `tfsdk:"module"`
	Function            types.String `tfsdk:"function"`
	Parameters          types.Map    `tfsdk:"parameters"`
	SensitiveParameters types.Map    `tfsdk:"sensitive_parameters"`
	Triggers            types.Map    `tfsdk:"triggers"`
	AllowDestructive    types.Bool   `tfsdk:"allow_destructive"`
	DestroyFunction     types.String `tfsdk:"destroy_function"`
	DestroyParameters   types.Map    `tfsdk:"destroy_parameters"`
	Result              types.String `tfsdk:"result"`
}

func (r *uapiCallResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_uapi_call"
}

func (r *uapiCallResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	replaceString := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	replaceMap := []planmodifier.Map{mapplanmodifier.RequiresReplace()}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Runs any function of the [cPanel UAPI](https://api.docs.cpanel.net) once, for features without a dedicated resource. " +
			"The call runs again when the function, its parameters or `triggers` change. Terraform cannot detect changes made outside of it, so prefer a dedicated resource when one exists.",
		Attributes: map[string]schema.Attribute{
			"module": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The UAPI module, for example `SSL`.",
				Validators:          uapiNameValidators(),
				PlanModifiers:       replaceString,
			},
			"function": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The UAPI function, for example `start_autossl_check`.",
				Validators:          uapiNameValidators(),
				PlanModifiers:       replaceString,
			},
			"parameters": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The function parameters.",
				PlanModifiers:       replaceMap,
			},
			"sensitive_parameters": schema.MapAttribute{
				Optional:            true,
				Sensitive:           true,
				ElementType:         types.StringType,
				MarkdownDescription: "More parameters whose values are hidden from the output. They are still stored in the state.",
				PlanModifiers:       replaceMap,
			},
			"triggers": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Any values that run the call again when they change.",
				PlanModifiers:       replaceMap,
			},
			"allow_destructive": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Must be `true` when the name of `function` suggests that it deletes or disables something.",
			},
			"destroy_function": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A function of the same module to run on destruction. Nothing runs by default.",
				Validators:          uapiNameValidators(),
			},
			"destroy_parameters": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The parameters of `destroy_function`.",
			},
			"result": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "The `data` field of the response in JSON.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *uapiCallResource) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var config uapiCallResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Null and unknown strings read as empty, which matches no rule below.
	module, function := config.Module.ValueString(), config.Function.ValueString()
	for attribute, name := range map[string]string{
		"function":         function,
		"destroy_function": config.DestroyFunction.ValueString(),
	} {
		if err := checkUAPIReserved(module, name); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root(attribute), "Function has a dedicated resource", err.Error())
		}
	}
	if uapiDestructivePattern.MatchString(function) &&
		!config.AllowDestructive.IsUnknown() && !config.AllowDestructive.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_destructive"),
			"Destructive function",
			fmt.Sprintf("%s::%s looks destructive. Set allow_destructive to true to run it.", module, function),
		)
	}
	if config.DestroyFunction.IsNull() && !config.DestroyParameters.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("destroy_parameters"),
			"Missing destroy_function",
			"destroy_parameters has no effect without destroy_function.",
		)
	}
}

func (r *uapiCallResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan uapiCallResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	parameters := stringMap(ctx, plan.Parameters, &resp.Diagnostics)
	maps.Copy(parameters, stringMap(ctx, plan.SensitiveParameters, &resp.Diagnostics))
	if resp.Diagnostics.HasError() {
		return
	}

	module, function := plan.Module.ValueString(), plan.Function.ValueString()
	// Names that were unknown at validation time are checked here.
	if err := checkUAPIReserved(module, function); err != nil {
		resp.Diagnostics.AddError("Function has a dedicated resource", err.Error())
		return
	}
	if uapiDestructivePattern.MatchString(function) && !plan.AllowDestructive.ValueBool() {
		resp.Diagnostics.AddError("Destructive function", "Set allow_destructive to true to run "+module+"::"+function+".")
		return
	}

	result, err := callUAPI[json.RawMessage](ctx, r.client, http.MethodPost, module, function, parameters)
	if err != nil {
		detail := err.Error()
		if len(plan.SensitiveParameters.Elements()) > 0 {
			detail = sensitiveMutationError(err, module+"::"+function).Error()
		}
		resp.Diagnostics.AddError("UAPI call failed", detail)
		return
	}
	plan.Result = types.StringValue(string(result))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read keeps the state: a one-time call has no remote object to compare with.
func (r *uapiCallResource) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

// Update only records settings that matter at destruction.
func (r *uapiCallResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan uapiCallResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *uapiCallResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state uapiCallResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	parameters := stringMap(ctx, state.DestroyParameters, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || state.DestroyFunction.IsNull() {
		return
	}

	module, function := state.Module.ValueString(), state.DestroyFunction.ValueString()
	err := checkUAPIReserved(module, function)
	if err == nil {
		_, err = callUAPI[any](ctx, r.client, http.MethodPost, module, function, parameters)
	}
	if err != nil {
		resp.Diagnostics.AddError("UAPI call failed", err.Error())
	}
}

func stringMap(ctx context.Context, value types.Map, diagnostics *diag.Diagnostics) map[string]string {
	result := map[string]string{}
	if !value.IsNull() && !value.IsUnknown() {
		diagnostics.Append(value.ElementsAs(ctx, &result, false)...)
	}

	return result
}
