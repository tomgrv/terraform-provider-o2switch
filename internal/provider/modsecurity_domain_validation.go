package provider

import "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/modsecurity"

func validateModSecurityDomainDefinition(
	definition modsecurity.Definition,
) error {
	return validateDomainName(definition.Domain)
}
