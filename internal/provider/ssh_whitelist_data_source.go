package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &sshWhitelistDataSource{}

func NewSSHWhitelistDataSource() datasource.DataSource {
	return &sshWhitelistDataSource{}
}

type sshWhitelistDataSource struct {
	uapiDataSource
}

type sshWhitelistDataSourceModel struct {
	SlotsUsed types.Int64              `tfsdk:"slots_used"`
	CallerIP  types.String             `tfsdk:"caller_ip"`
	Entries   []sshWhitelistEntryModel `tfsdk:"entries"`
}

type sshWhitelistEntryModel struct {
	Address   types.String `tfsdk:"address"`
	Port      types.Int64  `tfsdk:"port"`
	Direction types.String `tfsdk:"direction"`
	UpdatedOn types.String `tfsdk:"updated_on"`
}

func (d *sshWhitelistDataSource) Metadata(
	_ context.Context,
	req datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_ssh_whitelist"
}

func (d *sshWhitelistDataSource) Schema(
	_ context.Context,
	_ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the exceptions of the o2switch firewall (cPanel tool \"Autorisation SSH\").",
		Attributes: map[string]schema.Attribute{
			"slots_used": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The number of exceptions in use, out of five.",
			},
			"caller_ip": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The IP address from which o2switch sees Terraform connect.",
			},
			"entries": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The firewall rules. One SSH exception has an `in` and an `out` rule.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"address": schema.StringAttribute{
						Computed: true, MarkdownDescription: "The authorized address.",
					},
					"port": schema.Int64Attribute{
						Computed: true, MarkdownDescription: "The authorized port.",
					},
					"direction": schema.StringAttribute{
						Computed: true, MarkdownDescription: "`in` or `out`.",
					},
					"updated_on": schema.StringAttribute{
						Computed: true, MarkdownDescription: "The date of the last change, as `dd/mm/yyyy`.",
					},
				}},
			},
		},
	}
}

func (d *sshWhitelistDataSource) Read(
	ctx context.Context,
	_ datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	whitelist, err := readSSHWhitelist(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the o2switch SSH whitelist", err.Error())
		return
	}

	model := sshWhitelistDataSourceModel{
		SlotsUsed: types.Int64Value(int64(whitelist.Count)),
		CallerIP:  types.StringValue(whitelist.IP),
		Entries:   []sshWhitelistEntryModel{},
	}
	for _, entry := range whitelist.List {
		model.Entries = append(model.Entries, sshWhitelistEntryModel{
			Address:   types.StringValue(entry.Address),
			Port:      types.Int64Value(int64(entry.Port)),
			Direction: types.StringValue(entry.Direction),
			UpdatedOn: types.StringValue(entry.UpdateDate),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
