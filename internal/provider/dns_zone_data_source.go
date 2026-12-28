package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	cpaneldns "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/dns"
)

var _ datasource.DataSourceWithConfigure = &dnsZoneDataSource{}

func NewDNSZoneDataSource() datasource.DataSource {
	return &dnsZoneDataSource{}
}

type dnsZoneDataSource struct {
	uapiDataSource
}

type dnsZoneModel struct {
	Zone    types.String         `tfsdk:"zone"`
	Serial  types.Int64          `tfsdk:"serial"`
	Records []dnsZoneRecordModel `tfsdk:"records"`
}

type dnsZoneRecordModel struct {
	LineIndex types.Int64    `tfsdk:"line_index"`
	Name      types.String   `tfsdk:"name"`
	Type      types.String   `tfsdk:"type"`
	TTL       types.Int64    `tfsdk:"ttl"`
	Data      []types.String `tfsdk:"data"`
}

func (d *dnsZoneDataSource) Metadata(
	_ context.Context,
	req datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_dns_zone"
}

func (d *dnsZoneDataSource) Schema(
	_ context.Context,
	_ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists every record of a DNS zone. Import a record into `o2switch_dns_record` with the ID `zone/line_index`.",
		Attributes: map[string]schema.Attribute{
			"zone": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The DNS zone without a trailing dot.",
				Validators:          strictDomainValidators(),
			},
			"serial": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The SOA serial number.",
			},
			"records": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The records, in zone file order.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"line_index": schema.Int64Attribute{
						Computed: true, MarkdownDescription: "The current position in the zone file.",
					},
					"name": schema.StringAttribute{
						Computed: true, MarkdownDescription: "The name relative to the zone, or `@` for the zone apex.",
					},
					"type": schema.StringAttribute{
						Computed: true, MarkdownDescription: "The record type.",
					},
					"ttl": schema.Int64Attribute{
						Computed: true, MarkdownDescription: "The time to live in seconds.",
					},
					"data": schema.ListAttribute{
						Computed: true, ElementType: types.StringType, MarkdownDescription: "The ordered data fields.",
					},
				}},
			},
		},
	}
}

func (d *dnsZoneDataSource) Read(
	ctx context.Context,
	req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var model dnsZoneModel
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("zone"), &model.Zone)...)
	if resp.Diagnostics.HasError() {
		return
	}

	zone, err := cpaneldns.NewClient(d.client).ParseZone(ctx, model.Zone.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the DNS zone", err.Error())
		return
	}
	model.Serial = types.Int64Value(zone.Serial)
	model.Records = []dnsZoneRecordModel{}
	for _, record := range zone.Records {
		data := []types.String{}
		for _, value := range record.Data {
			data = append(data, types.StringValue(value))
		}
		model.Records = append(model.Records, dnsZoneRecordModel{
			LineIndex: types.Int64Value(record.LineIndex),
			Name:      types.StringValue(record.Name),
			Type:      types.StringValue(record.Type),
			TTL:       types.Int64Value(record.TTL),
			Data:      data,
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
