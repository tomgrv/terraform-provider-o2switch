package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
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
	_ resource.ResourceWithConfigure   = &sslInstallationResource{}
	_ resource.ResourceWithImportState = &sslInstallationResource{}
)

func NewSSLInstallationResource() resource.Resource {
	return &sslInstallationResource{}
}

type sslInstallationResource struct {
	uapiResource
}

type sslInstallationModel struct {
	Domain      types.String `tfsdk:"domain"`
	Certificate types.String `tfsdk:"certificate"`
	PrivateKey  types.String `tfsdk:"private_key"`
	CABundle    types.String `tfsdk:"ca_bundle"`
}

func (r *sslInstallationResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_ssl_installation"
}

func (r *sslInstallationResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Installs a certificate on the website of a domain and replaces the one in use. " +
			"AutoSSL can replace an expired certificate: add `o2switch_autossl_exclusion` to prevent it. " +
			"Destroying the resource uninstalls the certificate, unless another one was installed since.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A domain of the o2switch account.",
				Validators:          strictDomainValidators(),
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"certificate": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The certificate in PEM format, without its chain.",
			},
			"private_key": schema.StringAttribute{
				Required:  true,
				Sensitive: true,
				WriteOnly: true,
				MarkdownDescription: "The private key of the certificate in PEM format. It is never stored in the state, " +
					"and is sent again only when `certificate` or `ca_bundle` changes.",
			},
			"ca_bundle": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The intermediate certificates in PEM format. cPanel finds them itself for most authorities. Changes made outside Terraform are not detected.",
			},
		},
	}
}

type installedCertificate struct {
	ServerName  string   `json:"servername"`
	Domains     []string `json:"domains"`
	Certificate string   `json:"certificate_text"`
}

func readInstalledCertificate(ctx context.Context, client *cpanelapi.Client, domain string) (string, error) {
	hosts, err := callUAPI[[]installedCertificate](ctx, client, http.MethodGet, "SSL", "installed_hosts", nil)
	if err != nil {
		return "", err
	}
	for _, host := range hosts {
		if host.ServerName == domain || slices.Contains(host.Domains, domain) {
			return host.Certificate, nil
		}
	}

	return "", nil
}

func sameCertificate(left, right string) bool {
	leftBlock, _ := pem.Decode([]byte(left))
	rightBlock, _ := pem.Decode([]byte(right))

	return leftBlock != nil && rightBlock != nil && bytes.Equal(leftBlock.Bytes, rightBlock.Bytes)
}

// install returns an error message, or an empty string on success.
func (r *sslInstallationResource) install(ctx context.Context, plan sslInstallationModel, key string) string {
	domain, certificate := plan.Domain.ValueString(), plan.Certificate.ValueString()
	// The key mismatch text never quotes the key itself.
	if _, err := tls.X509KeyPair([]byte(certificate), []byte(key)); err != nil {
		return "The certificate and private key do not form a valid pair: " + err.Error()
	}

	parameters := map[string]string{"domain": domain, "cert": certificate, "key": key}
	if bundle := plan.CABundle.ValueString(); bundle != "" {
		parameters["cabundle"] = bundle
	}
	if _, err := callUAPI[any](ctx, r.client, http.MethodPost, "SSL", "install_ssl", parameters); err != nil {
		return sensitiveMutationError(err, "certificate installation").Error()
	}

	installed, err := readInstalledCertificate(ctx, r.client, domain)
	if err != nil {
		return "The certificate was sent but could not be verified: " + err.Error()
	}
	if !sameCertificate(installed, certificate) {
		return "cPanel reported success but the domain does not use the certificate."
	}

	return ""
}

func (r *sslInstallationResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan sslInstallationModel
	var key types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("private_key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if problem := r.install(ctx, plan, key.ValueString()); problem != "" {
		resp.Diagnostics.AddError("Unable to install the certificate", problem)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sslInstallationResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state sslInstallationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	installed, err := readInstalledCertificate(ctx, r.client, state.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read installed certificates", err.Error())
		return
	}
	if installed == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	if !sameCertificate(installed, state.Certificate.ValueString()) {
		state.Certificate = types.StringValue(installed)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *sslInstallationResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan sslInstallationModel
	var key types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("private_key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if problem := r.install(ctx, plan, key.ValueString()); problem != "" {
		resp.Diagnostics.AddError("Unable to install the certificate", problem)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *sslInstallationResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state sslInstallationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := state.Domain.ValueString()

	installed, err := readInstalledCertificate(ctx, r.client, domain)
	if err == nil && sameCertificate(installed, state.Certificate.ValueString()) {
		_, err = callUAPI[any](ctx, r.client, http.MethodPost, "SSL", "delete_ssl", map[string]string{"domain": domain})
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to uninstall the certificate", err.Error())
	}
}

func (r *sslInstallationResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("domain"), req, resp)
}
