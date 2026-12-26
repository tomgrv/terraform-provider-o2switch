package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	cpanelapi "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
)

// uapiResource gives a resource the shared cPanel client.
type uapiResource struct {
	client *cpanelapi.Client
}

func (r *uapiResource) Configure(
	_ context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	r.client = uapiClientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

// uapiDataSource gives a data source the shared cPanel client.
type uapiDataSource struct {
	client *cpanelapi.Client
}

func (d *uapiDataSource) Configure(
	_ context.Context,
	req datasource.ConfigureRequest,
	resp *datasource.ConfigureResponse,
) {
	d.client = uapiClientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func uapiClientFromProviderData(data any, diagnostics *diag.Diagnostics) *cpanelapi.Client {
	if data == nil {
		return nil
	}

	providerData, _ := data.(map[string]interface{})
	client, ok := providerData["uapi"].(*cpanelapi.Client)
	if !ok {
		diagnostics.AddError(
			"Unexpected Provider Data Type",
			fmt.Sprintf("Expected a map holding *cpanel.Client, got: %T.", data),
		)
	}

	return client
}

// callUAPI executes one UAPI function and decodes its data field.
func callUAPI[T any](
	ctx context.Context,
	client *cpanelapi.Client,
	method string,
	module string,
	function string,
	parameters map[string]string,
) (T, error) {
	var response struct {
		Data T `json:"data"`
	}
	err := client.ExecuteUAPIOperation(ctx, method, module, function, parameters, &response)

	return response.Data, err
}

// looseNumber decodes numbers that cPanel returns either bare or as strings.
type looseNumber float64

func (n *looseNumber) UnmarshalJSON(data []byte) error {
	text := strings.Trim(string(data), `"`)
	if text == "" || text == "null" {
		*n = 0
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return fmt.Errorf("decode cPanel number %s: %w", data, err)
	}
	*n = looseNumber(value)

	return nil
}

var _ json.Unmarshaler = (*looseNumber)(nil)

// stringCheck adapts a plain check function to a schema validator.
type stringCheck struct {
	description string
	check       func(string) error
}

func (v stringCheck) Description(context.Context) string         { return v.description }
func (v stringCheck) MarkdownDescription(context.Context) string { return v.description }

func (v stringCheck) ValidateString(
	_ context.Context,
	req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if err := v.check(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value", err.Error())
	}
}

func strictDomainValidators() []validator.String {
	return []validator.String{
		stringCheck{"must be a lowercase domain name", validateDomainName},
	}
}
