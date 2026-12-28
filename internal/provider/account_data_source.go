package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	cpanelapi "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
)

var _ datasource.DataSourceWithConfigure = &accountDataSource{}

func NewAccountDataSource() datasource.DataSource {
	return &accountDataSource{}
}

type accountDataSource struct {
	uapiDataSource
}

type accountModel struct {
	Username      types.String  `tfsdk:"username"`
	PrimaryDomain types.String  `tfsdk:"primary_domain"`
	ContactEmail  types.String  `tfsdk:"contact_email"`
	Plan          types.String  `tfsdk:"plan"`
	Home          types.String  `tfsdk:"home"`
	IPAddress     types.String  `tfsdk:"ip_address"`
	DiskUsedMB    types.Float64 `tfsdk:"disk_used_mb"`
	DiskLimitMB   types.Float64 `tfsdk:"disk_limit_mb"`
	InodesUsed    types.Int64   `tfsdk:"inodes_used"`
	InodesLimit   types.Int64   `tfsdk:"inodes_limit"`
}

func (d *accountDataSource) Metadata(
	_ context.Context,
	req datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_account"
}

func (d *accountDataSource) Schema(
	_ context.Context,
	_ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	text := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: description}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the o2switch account that the provider is connected to, and its disk quota.",
		Attributes: map[string]schema.Attribute{
			"username":       text("The cPanel username."),
			"primary_domain": text("The primary domain."),
			"contact_email":  text("The contact address."),
			"plan":           text("The hosting plan."),
			"home":           text("The absolute path of the home directory."),
			"ip_address":     text("The IP address of the websites, to use in DNS records."),
			"disk_used_mb": schema.Float64Attribute{
				Computed: true, MarkdownDescription: "The disk space used, in megabytes.",
			},
			"disk_limit_mb": schema.Float64Attribute{
				Computed: true, MarkdownDescription: "The disk space limit in megabytes, or `0` when unlimited.",
			},
			"inodes_used": schema.Int64Attribute{
				Computed: true, MarkdownDescription: "The number of files and directories.",
			},
			"inodes_limit": schema.Int64Attribute{
				Computed: true, MarkdownDescription: "The limit of files and directories, or `0` when unlimited.",
			},
		},
	}
}

func (d *accountDataSource) Read(
	ctx context.Context,
	_ datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	user, err := callUAPI[struct {
		User         string `json:"user"`
		Domain       string `json:"domain"`
		ContactEmail string `json:"contact_email"`
		Plan         string `json:"plan"`
		Home         string `json:"home"`
		IP           string `json:"ip"`
	}](ctx, d.client, http.MethodGet, cpanelapi.ModuleVariables, "get_user_information", nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the account", err.Error())
		return
	}
	quota, err := callUAPI[struct {
		MegabytesUsed looseNumber `json:"megabytes_used"`
		MegabyteLimit looseNumber `json:"megabyte_limit"`
		InodesUsed    looseNumber `json:"inodes_used"`
		InodeLimit    looseNumber `json:"inode_limit"`
	}](ctx, d.client, http.MethodGet, "Quota", "get_quota_info", nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the disk quota", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &accountModel{
		Username:      types.StringValue(user.User),
		PrimaryDomain: types.StringValue(user.Domain),
		ContactEmail:  types.StringValue(user.ContactEmail),
		Plan:          types.StringValue(user.Plan),
		Home:          types.StringValue(user.Home),
		IPAddress:     types.StringValue(user.IP),
		DiskUsedMB:    types.Float64Value(float64(quota.MegabytesUsed)),
		DiskLimitMB:   types.Float64Value(float64(quota.MegabyteLimit)),
		InodesUsed:    types.Int64Value(int64(quota.InodesUsed)),
		InodesLimit:   types.Int64Value(int64(quota.InodeLimit)),
	})...)
}
