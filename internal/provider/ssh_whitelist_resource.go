package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.ResourceWithConfigure   = &sshWhitelistResource{}
	_ resource.ResourceWithImportState = &sshWhitelistResource{}
)

func NewSSHWhitelistResource() resource.Resource {
	return &sshWhitelistResource{}
}

type sshWhitelistResource struct {
	uapiResource
}

type sshWhitelistModel struct {
	Address types.String `tfsdk:"address"`
	Port    types.Int64  `tfsdk:"port"`
}

func (r *sshWhitelistResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_ssh_whitelist"
}

func (r *sshWhitelistResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Authorizes one IP address in the o2switch firewall (cPanel tool \"Autorisation SSH\"). " +
			"o2switch allows five exceptions per account in total. An addition can take up to 35 seconds, and a removal takes about five minutes to reach the firewall. " +
			"See the [o2switch documentation](https://faq.o2switch.fr/cpanel/outils/exception-parefeu/).",
		Attributes: map[string]schema.Attribute{
			"address": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The IP address to authorize, in canonical form.",
				Validators:          []validator.String{stringCheck{"must be an IP address", validateIPAddress}},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"port": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				Default:  int64default.StaticInt64(22),
				MarkdownDescription: "The port to authorize: `22` for SSH (default), or `27017`, `27018`, `27019` (MongoDB) and `8888`, " +
					"which o2switch opens for outbound traffic only.",
				Validators:    []validator.Int64{int64validator.OneOf(22, 27017, 27018, 27019, 8888)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *sshWhitelistResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan sshWhitelistModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	address, port := plan.Address.ValueString(), plan.Port.ValueInt64()

	whitelist, err := readSSHWhitelist(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the o2switch SSH whitelist", err.Error())
		return
	}
	if len(whitelist.directions(address, port)) > 0 {
		resp.Diagnostics.AddError(
			"SSH whitelist entry already exists",
			fmt.Sprintf("Import it with the ID %q instead of creating it.", fmt.Sprintf("%s/%d", address, port)),
		)
		return
	}

	addErr := addSSHWhitelist(ctx, r.client, address, port)
	// o2switch can save the entry and still report that the firewall was slow to confirm it.
	whitelist, err = readSSHWhitelist(ctx, r.client)
	switch {
	case err != nil && addErr == nil:
		resp.Diagnostics.AddWarning("Unable to verify the SSH whitelist entry", err.Error())
	case err != nil:
		resp.Diagnostics.AddError(
			"Unable to add the SSH whitelist entry",
			fmt.Sprintf("%v. Terraform could not check whether the entry was saved: %v", addErr, err),
		)
		return
	case len(whitelist.directions(address, port)) == 0:
		detail := "o2switch reported success but the entry is not listed."
		if addErr != nil {
			detail = addErr.Error()
		}
		resp.Diagnostics.AddError("Unable to add the SSH whitelist entry", detail)
		return
	case addErr != nil:
		resp.Diagnostics.AddWarning(
			"The SSH whitelist entry was saved but may not be active yet",
			addErr.Error(),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sshWhitelistResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state sshWhitelistModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	whitelist, err := readSSHWhitelist(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the o2switch SSH whitelist", err.Error())
		return
	}
	if len(whitelist.directions(state.Address.ValueString(), state.Port.ValueInt64())) == 0 {
		resp.State.RemoveResource(ctx)
	}
}

func (r *sshWhitelistResource) Update(
	_ context.Context,
	_ resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	resp.Diagnostics.AddError("Unsupported update", "Changing an SSH whitelist entry requires replacement.")
}

func (r *sshWhitelistResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state sshWhitelistModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	address, port := state.Address.ValueString(), state.Port.ValueInt64()

	whitelist, err := readSSHWhitelist(ctx, r.client)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the o2switch SSH whitelist", err.Error())
		return
	}
	// The entry keeps using one of the five slots until every direction is removed.
	for _, direction := range whitelist.directions(address, port) {
		if err := removeSSHWhitelist(ctx, r.client, address, port, direction); err != nil {
			resp.Diagnostics.AddError(
				"Unable to remove the SSH whitelist entry",
				fmt.Sprintf("Direction %q: %v", direction, err),
			)
		}
	}
}

func (r *sshWhitelistResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	address, portText, found := strings.Cut(req.ID, "/")
	port, err := strconv.ParseInt(portText, 10, 64)
	if !found || err != nil || validateIPAddress(address) != nil {
		resp.Diagnostics.AddError("Invalid import ID", "Expected address/port, for example 203.0.113.10/22.")
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("address"), address)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("port"), port)...)
}
