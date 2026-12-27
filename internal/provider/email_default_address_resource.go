package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	cpanelapi "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
)

const (
	defaultAddressForward   = "forward"
	defaultAddressFail      = "fail"
	defaultAddressBlackhole = "blackhole"
	defaultAddressPipe      = "pipe"

	defaultAddressFailMessage = "No such person at this address"
)

var (
	_ resource.ResourceWithConfigure      = &emailDefaultAddressResource{}
	_ resource.ResourceWithImportState    = &emailDefaultAddressResource{}
	_ resource.ResourceWithValidateConfig = &emailDefaultAddressResource{}
)

func NewEmailDefaultAddressResource() resource.Resource {
	return &emailDefaultAddressResource{}
}

type emailDefaultAddressResource struct {
	uapiResource
}

type emailDefaultAddressModel struct {
	Domain      types.String `tfsdk:"domain"`
	Action      types.String `tfsdk:"action"`
	ForwardTo   types.String `tfsdk:"forward_to"`
	FailMessage types.String `tfsdk:"fail_message"`
	Previous    types.String `tfsdk:"previous_value"`
}

// defaultAddress is the parsed form of the raw Exim alias target cPanel returns.
type defaultAddress struct {
	action string
	target string
}

func parseDefaultAddress(raw string) defaultAddress {
	value := strings.TrimSpace(raw)
	if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
		value = value[1 : len(value)-1]
	}
	if message, found := strings.CutPrefix(value, ":fail:"); found {
		return defaultAddress{defaultAddressFail, strings.TrimSpace(message)}
	}
	if strings.HasPrefix(value, ":blackhole:") {
		return defaultAddress{action: defaultAddressBlackhole}
	}
	if command, found := strings.CutPrefix(value, "|"); found {
		return defaultAddress{defaultAddressPipe, strings.TrimSpace(command)}
	}

	return defaultAddress{defaultAddressForward, value}
}

// readDefaultAddress returns the raw target, or an empty string when the domain is absent.
func readDefaultAddress(ctx context.Context, client *cpanelapi.Client, domain string) (string, error) {
	entries, err := callUAPI[[]struct {
		Domain  string `json:"domain"`
		Address string `json:"defaultaddress"`
	}](ctx, client, http.MethodGet, cpanelapi.ModuleEmail, "list_default_address",
		map[string]string{"user": client.Auth.Username, "domain": domain})
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.Domain == domain {
			return entry.Address, nil
		}
	}

	return "", nil
}

func writeDefaultAddress(
	ctx context.Context,
	client *cpanelapi.Client,
	domain string,
	address defaultAddress,
) error {
	parameters := map[string]string{"domain": domain, "fwdopt": address.action}
	switch address.action {
	case defaultAddressForward:
		parameters["fwdopt"] = "fwd"
		parameters["fwdemail"] = address.target
	case defaultAddressFail:
		parameters["failmsgs"] = address.target
	case defaultAddressPipe:
		parameters["pipefwd"] = address.target
	}
	_, err := callUAPI[any](ctx, client, http.MethodPost, cpanelapi.ModuleEmail, "set_default_address", parameters)

	return err
}

func (r *emailDefaultAddressResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_email_default_address"
}

func (r *emailDefaultAddressResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the default address (catch-all) of a mail domain: what happens to messages sent to addresses that do not exist. " +
			"Every domain always has one, so creation takes it over and destruction restores the value found at that time.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The mail domain.",
				Validators:          strictDomainValidators(),
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"action": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`forward` sends messages to `forward_to`, `fail` rejects them with `fail_message`, `blackhole` drops them silently.",
				Validators: []validator.String{
					stringvalidator.OneOf(defaultAddressForward, defaultAddressFail, defaultAddressBlackhole),
				},
			},
			"forward_to": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The address, or the cPanel account username, that receives the messages. Required with `forward` only.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"fail_message": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The rejection message. Allowed with `fail` only. Defaults to `" + defaultAddressFailMessage + "`.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"previous_value": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The raw cPanel value found when Terraform took ownership, restored on destruction.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *emailDefaultAddressResource) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	resp *resource.ValidateConfigResponse,
) {
	var config emailDefaultAddressModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Action.IsUnknown() {
		return
	}

	action := config.Action.ValueString()
	if action == defaultAddressForward && config.ForwardTo.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("forward_to"), "Missing forward_to", "forward_to is required when action is forward.")
	}
	if action != defaultAddressForward && !config.ForwardTo.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("forward_to"), "Unexpected forward_to", "forward_to is allowed only when action is forward.")
	}
	if action != defaultAddressFail && !config.FailMessage.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("fail_message"), "Unexpected fail_message", "fail_message is allowed only when action is fail.")
	}
}

func (m emailDefaultAddressModel) desired() defaultAddress {
	address := defaultAddress{action: m.Action.ValueString()}
	switch address.action {
	case defaultAddressForward:
		address.target = m.ForwardTo.ValueString()
	case defaultAddressFail:
		address.target = defaultAddressFailMessage
		if !m.FailMessage.IsNull() {
			address.target = m.FailMessage.ValueString()
		}
	}

	return address
}

func (m *emailDefaultAddressModel) apply(address defaultAddress) {
	m.Action = types.StringValue(address.action)
	m.ForwardTo = types.StringNull()
	switch address.action {
	case defaultAddressForward, defaultAddressPipe:
		m.ForwardTo = types.StringValue(address.target)
		m.FailMessage = types.StringNull()
	case defaultAddressFail:
		if address.target != defaultAddressFailMessage || !m.FailMessage.IsNull() {
			m.FailMessage = types.StringValue(address.target)
		}
	default:
		m.FailMessage = types.StringNull()
	}
}

func (r *emailDefaultAddressResource) writeAndVerify(
	ctx context.Context,
	model emailDefaultAddressModel,
) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	domain, desired := model.Domain.ValueString(), model.desired()

	if err := writeDefaultAddress(ctx, r.client, domain, desired); err != nil {
		diagnostics.AddError("Unable to set the default address", err.Error())
		return diagnostics
	}
	raw, err := readDefaultAddress(ctx, r.client, domain)
	if err != nil {
		diagnostics.AddWarning("Unable to verify the default address", err.Error())
	} else if parseDefaultAddress(raw) != desired {
		diagnostics.AddError(
			"Unable to verify the default address",
			fmt.Sprintf("cPanel accepted the change for %q but now reports %q.", domain, raw),
		)
	}

	return diagnostics
}

func (r *emailDefaultAddressResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan emailDefaultAddressModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	previous, err := readDefaultAddress(ctx, r.client, plan.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the default address", err.Error())
		return
	}
	if previous == "" {
		resp.Diagnostics.AddError(
			"Mail domain not found",
			fmt.Sprintf("cPanel does not report a default address for %q.", plan.Domain.ValueString()),
		)
		return
	}
	plan.Previous = types.StringValue(previous)

	// Save the previous value even when verification fails, so that destruction can restore it.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	resp.Diagnostics.Append(r.writeAndVerify(ctx, plan)...)
}

func (r *emailDefaultAddressResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state emailDefaultAddressModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	raw, err := readDefaultAddress(ctx, r.client, state.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the default address", err.Error())
		return
	}
	if raw == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	state.apply(parseDefaultAddress(raw))
	if state.Previous.IsNull() {
		state.Previous = types.StringValue(raw)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *emailDefaultAddressResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan emailDefaultAddressModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.writeAndVerify(ctx, plan)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func (r *emailDefaultAddressResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state emailDefaultAddressModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := state.Domain.ValueString()

	raw, err := readDefaultAddress(ctx, r.client, domain)
	if err == nil && raw != "" && raw != state.Previous.ValueString() {
		err = writeDefaultAddress(ctx, r.client, domain, parseDefaultAddress(state.Previous.ValueString()))
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to restore the default address", err.Error())
	}
}

func (r *emailDefaultAddressResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("domain"), req, resp)
}
