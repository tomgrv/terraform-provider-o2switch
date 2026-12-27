package provider

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	cpanelapi "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
)

var (
	_ resource.ResourceWithConfigure   = &domainToggleResource{}
	_ resource.ResourceWithImportState = &domainToggleResource{}
)

// domainToggleResource manages a per-domain setting that is on while the
// resource exists and off otherwise.
type domainToggleResource struct {
	uapiResource

	typeSuffix  string
	label       string
	description string
	isOn        func(context.Context, *cpanelapi.Client, string) (bool, error)
	set         func(context.Context, *cpanelapi.Client, string, bool) error
}

type domainToggleModel struct {
	Domain types.String `tfsdk:"domain"`
}

func NewHTTPSRedirectResource() resource.Resource {
	return &domainToggleResource{
		typeSuffix: "_https_redirect",
		label:      "HTTPS redirect",
		description: "Redirects all HTTP traffic of a domain to HTTPS while the resource exists. " +
			"The domain needs a valid certificate first. Destroying the resource turns the redirect off.",
		isOn: httpsRedirectIsOn,
		set: func(ctx context.Context, client *cpanelapi.Client, domain string, on bool) error {
			state := "0"
			if on {
				state = "1"
			}
			_, err := callUAPI[any](ctx, client, http.MethodPost, "SSL", "toggle_ssl_redirect_for_domains",
				map[string]string{"domains": domain, "state": state})

			return err
		},
	}
}

func NewAutoSSLExclusionResource() resource.Resource {
	return &domainToggleResource{
		typeSuffix: "_autossl_exclusion",
		label:      "AutoSSL exclusion",
		description: "Excludes a domain from automatic AutoSSL certificates while the resource exists. " +
			"Destroying the resource lets AutoSSL manage the domain again.",
		isOn: func(ctx context.Context, client *cpanelapi.Client, domain string) (bool, error) {
			excluded, err := callUAPI[[]struct {
				Domain string `json:"excluded_domain"`
			}](ctx, client, http.MethodGet, "SSL", "get_autossl_excluded_domains", nil)
			for _, entry := range excluded {
				if entry.Domain == domain {
					return true, err
				}
			}

			return false, err
		},
		set: func(ctx context.Context, client *cpanelapi.Client, domain string, on bool) error {
			function := "remove_autossl_excluded_domains"
			if on {
				function = "add_autossl_excluded_domains"
			}
			_, err := callUAPI[any](ctx, client, http.MethodPost, "SSL", function,
				map[string]string{"domains": domain})

			return err
		},
	}
}

type httpsRedirectDomain struct {
	Domain             string       `json:"domain"`
	IsRedirecting      *looseNumber `json:"is_https_redirecting"`
	RedirectingAliases []string     `json:"parked_with_https_redirects"`
}

func httpsRedirectIsOn(ctx context.Context, client *cpanelapi.Client, domain string) (bool, error) {
	data, err := callUAPI[struct {
		Main   httpsRedirectDomain   `json:"main_domain"`
		Addons []httpsRedirectDomain `json:"addon_domains"`
		Subs   []httpsRedirectDomain `json:"sub_domains"`
	}](ctx, client, http.MethodGet, cpanelapi.ModuleDomainInfo, "domains_data",
		map[string]string{"format": "hash", "return_https_redirects_status": "1"})
	if err != nil {
		return false, err
	}

	for _, entry := range slices.Concat([]httpsRedirectDomain{data.Main}, data.Addons, data.Subs) {
		if entry.Domain == domain {
			if entry.IsRedirecting == nil {
				return false, fmt.Errorf("cPanel did not report the HTTPS redirect status of %q", domain)
			}
			return *entry.IsRedirecting != 0, nil
		}
		if slices.Contains(entry.RedirectingAliases, domain) {
			return true, nil
		}
	}

	return false, nil
}

func (r *domainToggleResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + r.typeSuffix
}

func (r *domainToggleResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: r.description,
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A domain of the o2switch account.",
				Validators:          strictDomainValidators(),
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *domainToggleResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan domainToggleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := plan.Domain.ValueString()

	on, err := r.isOn(ctx, r.client, domain)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the "+r.label, err.Error())
		return
	}
	if on {
		resp.Diagnostics.AddError(
			r.label+" already exists",
			fmt.Sprintf("Import it with the ID %q instead of creating it.", domain),
		)
		return
	}

	setErr := r.set(ctx, r.client, domain, true)
	on, err = r.isOn(ctx, r.client, domain)
	if !on {
		detail := "cPanel reported success but the setting is still off."
		if setErr != nil {
			detail = setErr.Error()
		} else if err != nil {
			detail = "The change was sent but could not be verified: " + err.Error()
		}
		resp.Diagnostics.AddError("Unable to enable the "+r.label, detail)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *domainToggleResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state domainToggleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	on, err := r.isOn(ctx, r.client, state.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the "+r.label, err.Error())
		return
	}
	if !on {
		resp.State.RemoveResource(ctx)
	}
}

func (r *domainToggleResource) Update(
	_ context.Context,
	_ resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	resp.Diagnostics.AddError("Unsupported update", "Changing the domain requires replacement.")
}

func (r *domainToggleResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state domainToggleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := state.Domain.ValueString()

	on, err := r.isOn(ctx, r.client, domain)
	if err == nil && on {
		err = r.set(ctx, r.client, domain, false)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to disable the "+r.label, err.Error())
	}
}

func (r *domainToggleResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("domain"), req, resp)
}
