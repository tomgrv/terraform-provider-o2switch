package provider

import (
	"context"
	"net/url"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/apachehandler"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/apitoken"
	cpanelboxtrapper "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/boxtrapper"
	cpanelcalendar "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/calendar"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/capabilities"
	cpanelcontact "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/contactinformation"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/cron"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/ddns"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/directoryindex"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/directoryprivacy"
	cpaneldns "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/dns"
	cpaneldomain "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/domain"
	cpanelmail "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/email"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/fileman"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/ftp"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/gpg"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/ipblock"
	cpanellocale "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/locale"
	cpanellogmanager "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/logmanager"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/mimetype"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/modsecurity"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/mysql"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/passenger"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/postgresql"
	cpanelredirect "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/redirect"
	cpanelresourceusage "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/resourceusage"
	cpanelspam "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/spamassassin"
	cpanelssh "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/ssh"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/sslcertificate"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/sslcsr"
	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/versioncontrol"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ provider.Provider = &cpanelProvider{}
)

// New is a helper function to simplify provider server and testing implementation.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &cpanelProvider{
			version: version,
		}
	}
}

// cpanelProvider is the provider implementation.
type cpanelProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// Metadata returns the provider type name.
func (p *cpanelProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "o2switch"
	resp.Version = p.version
}

// Schema defines the provider-level schema for configuration data.
func (p *cpanelProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Manages an o2switch shared hosting account through its cPanel API: domains, DNS, email, databases, SSL, files, cron jobs, applications, security settings and the o2switch SSH firewall whitelist.",
		MarkdownDescription: "Manages an o2switch shared hosting account through its cPanel API: domains, DNS, email, databases, SSL, files, cron jobs, applications, security settings and the o2switch SSH firewall whitelist.",
		Attributes: map[string]schema.Attribute{
			"username": schema.StringAttribute{
				Optional:            true,
				Description:         "The cPanel account username. May also be set with O2SWITCH_USERNAME.",
				MarkdownDescription: "The cPanel account username. May also be set with `O2SWITCH_USERNAME`.",
			},
			"api_token": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				Description:         "The cPanel API token. May also be set with O2SWITCH_API_TOKEN.",
				MarkdownDescription: "The cPanel API token. May also be set with `O2SWITCH_API_TOKEN`.",
			},
			"api_token_name": schema.StringAttribute{
				Optional:            true,
				Description:         "The cPanel name of the API token configuring this provider. May also be set with O2SWITCH_API_TOKEN_NAME and protects active or imported API token resources from unsafe rename or destruction.",
				MarkdownDescription: "The cPanel name of the API token configuring this provider. May also be set with `O2SWITCH_API_TOKEN_NAME` and protects active or imported API token resources from unsafe rename or destruction.",
			},
			"host": schema.StringAttribute{
				Optional:            true,
				Description:         "The o2switch server, for example server.o2switch.net, or a full HTTPS URL. The port defaults to 2083 for o2switch.net names. May also be set with O2SWITCH_HOST.",
				MarkdownDescription: "The o2switch server, for example `server.o2switch.net`, or a full HTTPS URL. The port defaults to 2083 for o2switch.net names. May also be set with `O2SWITCH_HOST`.",
			},
		},
	}
}

func (p *cpanelProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	// Retrieve provider data from configuration
	var config cpanelProviderModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If practitioner provided a configuration value for any of the
	// attributes, it must be a known value.

	if config.Username.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("username"),
			"Unknown o2switch cPanel API Username",
			"The provider cannot create the o2switch cPanel API client as there is an unknown configuration value for the o2switch cPanel API username. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the O2SWITCH_USERNAME environment variable.",
		)
	}

	if config.ApiToken.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_token"),
			"Unknown o2switch cPanel API Token",
			"The provider cannot create the o2switch cPanel API client as there is an unknown configuration value for the o2switch cPanel API token. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the O2SWITCH_API_TOKEN environment variable.",
		)
	}

	if config.ApiTokenName.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_token_name"),
			"Unknown o2switch cPanel API Token Name",
			"The provider cannot safely manage imported cPanel API tokens while the active token name is unknown. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the O2SWITCH_API_TOKEN_NAME environment variable.",
		)
	}

	if config.Host.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Unknown o2switch cPanel API Host",
			"The provider cannot create the o2switch cPanel API client as there is an unknown configuration value for the o2switch cPanel API host. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the O2SWITCH_HOST environment variable.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	// Default values to environment variables, but override
	// with Terraform configuration value if set.

	username := os.Getenv("O2SWITCH_USERNAME")
	apiToken := os.Getenv("O2SWITCH_API_TOKEN")
	apiTokenName := os.Getenv("O2SWITCH_API_TOKEN_NAME")
	host := os.Getenv("O2SWITCH_HOST")

	if !config.Username.IsNull() {
		username = config.Username.ValueString()
	}

	if !config.ApiToken.IsNull() {
		apiToken = config.ApiToken.ValueString()
	}

	if !config.ApiTokenName.IsNull() {
		apiTokenName = config.ApiTokenName.ValueString()
	}

	if !config.Host.IsNull() {
		host = config.Host.ValueString()
	}

	// If any of the expected configurations are missing, return
	// errors with provider-specific guidance.

	if username == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("username"),
			"Missing o2switch cPanel API Username",
			"The provider cannot create the o2switch cPanel API client as there is a missing or empty value for the o2switch cPanel API username. "+
				"Set the username value in the configuration or use the O2SWITCH_USERNAME environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}

	if apiToken == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_token"),
			"Missing o2switch cPanel API Token",
			"The provider cannot create the o2switch cPanel API client as there is a missing or empty value for the o2switch cPanel API token. "+
				"Set the cpanel token value in the configuration or use the O2SWITCH_API_TOKEN environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}

	if host == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Missing o2switch cPanel API Host",
			"The provider cannot create the o2switch cPanel API client as there is a missing or empty value for the o2switch cPanel API host. "+
				"Set the host value in the configuration or use the O2SWITCH_HOST environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	ctx = tflog.SetField(ctx, "cpanel_host", host)
	ctx = tflog.SetField(ctx, "cpanel_username", username)
	tflog.Info(ctx, "Creating cPanel client")

	// Create a new cpanel client using the configuration values
	client, err := cpanel.NewClient(normalizeHost(host), username, apiToken)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Create cPanel API Client",
			"An unexpected error occurred when creating the o2switch cPanel API client. "+
				"If the error is not clear, please contact the provider developers.\n\n"+
				"cPanel client error: "+err.Error(),
		)
		return
	}

	// Initialize module clients
	apacheHandlerClient := apachehandler.NewClient(client)
	apiTokenClient := apitoken.NewClient(client)
	boxTrapperClient := cpanelboxtrapper.NewClient(client)
	calendarClient := cpanelcalendar.NewClient(client)
	capabilitiesClient := capabilities.NewClient(client)
	contactInformationClient := cpanelcontact.NewClient(client)
	cronClient := cron.NewClient(client)
	directoryIndexClient := directoryindex.NewClient(client)
	directoryPrivacyClient := directoryprivacy.NewClient(client)
	dnsClient := cpaneldns.NewClient(client)
	domainClient := cpaneldomain.NewClient(client)
	dynamicDNSClient := ddns.NewClient(client)
	emailClient := cpanelmail.NewClient(client)
	filemanClient := fileman.NewClient(client)
	ftpClient := ftp.NewClient(client)
	gpgClient := gpg.NewClient(client)
	ipBlockClient := ipblock.NewClient(client)
	localeClient := cpanellocale.NewClient(client)
	logManagerClient := cpanellogmanager.NewClient(client)
	mimeTypeClient := mimetype.NewClient(client)
	modSecurityClient := modsecurity.NewClient(client)
	mySQLClient := mysql.NewClient(client)
	passengerClient := passenger.NewClient(client)
	postgreSQLClient := postgresql.NewClient(client)
	redirectClient := cpanelredirect.NewClient(client)
	resourceUsageClient := cpanelresourceusage.NewClient(client)
	sshClient := cpanelssh.NewClient(client)
	spamAssassinClient := cpanelspam.NewClient(client)
	sslCertificateClient := sslcertificate.NewClient(client)
	sslCSRClient := sslcsr.NewClient(client)
	versionControlClient := versioncontrol.NewClient(client)

	// Make the module clients available during DataSource and Resource
	// type Configure methods.
	resp.DataSourceData = map[string]interface{}{
		"uapi":               client,
		"apachehandler":      apacheHandlerClient,
		"apitoken":           apiTokenClient,
		"boxtrapper":         boxTrapperClient,
		"calendar":           calendarClient,
		"capabilities":       capabilitiesClient,
		"contactinformation": contactInformationClient,
		"cron":               cronClient,
		"directoryindex":     directoryIndexClient,
		"directoryprivacy":   directoryPrivacyClient,
		"dns":                dnsClient,
		"domain":             domainClient,
		"ddns":               dynamicDNSClient,
		"email":              emailClient,
		"fileman":            filemanClient,
		"ftp":                ftpClient,
		"gpg":                gpgClient,
		"ipblock":            ipBlockClient,
		"locale":             localeClient,
		"logmanager":         logManagerClient,
		"mimetype":           mimeTypeClient,
		"modsecurity":        modSecurityClient,
		"mysql":              mySQLClient,
		"passenger":          passengerClient,
		"postgresql":         postgreSQLClient,
		"redirect":           redirectClient,
		"resourceusage":      resourceUsageClient,
		"ssh":                sshClient,
		"spamassassin":       spamAssassinClient,
		"sslcertificate":     sslCertificateClient,
		"sslcsr":             sslCSRClient,
		"versioncontrol":     versionControlClient,
	}
	resp.ResourceData = map[string]interface{}{
		"uapi":               client,
		"apachehandler":      apacheHandlerClient,
		"apitoken":           apiTokenClient,
		"api_token_name":     apiTokenName,
		"boxtrapper":         boxTrapperClient,
		"calendar":           calendarClient,
		"contactinformation": contactInformationClient,
		"cron":               cronClient,
		"directoryindex":     directoryIndexClient,
		"directoryprivacy":   directoryPrivacyClient,
		"dns":                dnsClient,
		"domain":             domainClient,
		"ddns":               dynamicDNSClient,
		"email":              emailClient,
		"fileman":            filemanClient,
		"ftp":                ftpClient,
		"gpg":                gpgClient,
		"ipblock":            ipBlockClient,
		"locale":             localeClient,
		"logmanager":         logManagerClient,
		"mimetype":           mimeTypeClient,
		"modsecurity":        modSecurityClient,
		"mysql":              mySQLClient,
		"passenger":          passengerClient,
		"postgresql":         postgreSQLClient,
		"redirect":           redirectClient,
		"spamassassin":       spamAssassinClient,
		"sslcertificate":     sslCertificateClient,
		"sslcsr":             sslCSRClient,
		"versioncontrol":     versionControlClient,
	}

	tflog.Info(ctx, "Configured module clients", map[string]any{"success": true})
}

// DataSources defines the data sources implemented in the provider.
func (p *cpanelProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewAccountDataSource,
		NewAccountCapabilitiesDataSource,
		NewAccountEmailFilterDataSource,
		NewAddonDomainDataSource,
		NewApacheHandlerDataSource,
		NewAPITokenDataSource,
		NewBoxTrapperSettingsDataSource,
		NewCalendarDelegateDataSource,
		NewCalendarDelegatesDataSource,
		NewCronJobDataSource,
		NewDAVUsersDataSource,
		NewDirectoryIndexDataSource,
		NewDirectoryPrivacyDataSource,
		NewDirectoryPrivacyUserDataSource,
		NewDNSRecordDataSource,
		NewDNSZoneDataSource,
		NewDomainAliasDataSource,
		NewDomainsDataSource,
		NewDynamicDNSDataSource,
		NewEmailAccountDataSource,
		NewEmailAccountsDataSource,
		NewEmailAccountSuspensionDataSource,
		NewEmailAutoResponderDataSource,
		NewEmailAutoRespondersDataSource,
		NewEmailDomainForwarderDataSource,
		NewEmailDomainForwardersDataSource,
		NewEmailDomainsDataSource,
		NewEmailFilterDataSource,
		NewEmailForwarderDataSource,
		NewEmailMailingListDataSource,
		NewEmailMailingListsDataSource,
		NewEmailRoutingDataSource,
		NewEmailRoutingsDataSource,
		NewFilesystemDirectoryDataSource,
		NewFilesystemTextFileDataSource,
		NewFTPAccountDataSource,
		NewGPGPublicKeyDataSource,
		NewGitRepositoryDataSource,
		NewIPBlockDataSource,
		NewLocaleDataSource,
		NewLogSettingsDataSource,
		NewNotificationPreferencesDataSource,
		NewMIMETypeDataSource,
		NewModSecurityDomainDataSource,
		NewMySQLDatabaseDataSource,
		NewMySQLDatabasesDataSource,
		NewMySQLRemoteHostDataSource,
		NewMySQLRemoteHostsDataSource,
		NewMySQLRestrictionsDataSource,
		NewMySQLUserDataSource,
		NewMySQLUsersDataSource,
		NewPassengerApplicationDataSource,
		NewPostgreSQLDatabaseDataSource,
		NewPostgreSQLUserDataSource,
		NewRedirectDataSource,
		NewResourceUsageDataSource,
		NewSSHPublicKeyDataSource,
		NewSSHPublicKeysDataSource,
		NewSSHWhitelistDataSource,
		NewSpamPreferenceDataSource,
		NewSSLCertificateDataSource,
		NewSSLCertificatesDataSource,
		NewSSLCSRDataSource,
		NewSSLCSRsDataSource,
		NewSSLInstalledHostsDataSource,
		NewSSLKeysDataSource,
		NewSubdomainDataSource,
		NewUAPICallDataSource,
	}
}

// Resources defines the resources implemented in the provider.
func (p *cpanelProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewAddonDomainResource,
		NewAccountEmailFilterResource,
		NewApacheHandlerResource,
		NewAPITokenResource,
		NewAutoSSLExclusionResource,
		NewBoxTrapperSettingsResource,
		NewCalendarDelegateResource,
		NewCronJobResource,
		NewDirectoryIndexResource,
		NewDirectoryPrivacyResource,
		NewDirectoryPrivacyUserResource,
		NewDNSRecordResource,
		NewDomainAliasResource,
		NewDynamicDNSResource,
		NewEmailAccountResource,
		NewEmailAccountSuspensionResource,
		NewEmailAutoResponderResource,
		NewEmailDefaultAddressResource,
		NewEmailDomainForwarderResource,
		NewEmailFilterResource,
		NewEmailForwarderResource,
		NewEmailMailingListResource,
		NewEmailRoutingResource,
		NewFilesystemDirectoryResource,
		NewFilesystemTextFileResource,
		NewFTPAccountResource,
		NewGPGPublicKeyResource,
		NewGitRepositoryResource,
		NewHTTPSRedirectResource,
		NewIPBlockResource,
		NewLocaleResource,
		NewLogSettingsResource,
		NewNotificationPreferencesResource,
		NewMIMETypeResource,
		NewModSecurityDomainResource,
		NewMySQLDatabaseResource,
		NewMySQLRemoteHostResource,
		NewMySQLUserResource,
		NewPassengerApplicationResource,
		NewPostgreSQLDatabaseResource,
		NewPostgreSQLUserResource,
		NewRedirectResource,
		NewSpamPreferenceResource,
		NewSSLCertificateResource,
		NewSSLCSRResource,
		NewSSLInstallationResource,
		NewSSHWhitelistResource,
		NewSubdomainResource,
		NewUAPICallResource,
	}
}

// cpanelProviderModel maps provider schema data to a Go type.
type cpanelProviderModel struct {
	Username     types.String `tfsdk:"username"`
	ApiToken     types.String `tfsdk:"api_token"`
	ApiTokenName types.String `tfsdk:"api_token_name"`
	Host         types.String `tfsdk:"host"`
}

// normalizeHost accepts a bare o2switch server name and adds the cPanel port.
func normalizeHost(host string) string {
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	parsed, err := url.Parse(host)
	if err == nil && parsed.Port() == "" && strings.HasSuffix(parsed.Hostname(), ".o2switch.net") {
		parsed.Host += ":2083"
		return parsed.String()
	}

	return host
}
