package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	cpanelredirect "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/redirect"
)

func TestAccRedirectDataSource(t *testing.T) {
	domain := testAccMainDomain(t)
	source := testAccRedirectSource("datasource")
	destination := testAccRedirectDestination("datasource")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckRedirectsDestroyed(domain, source),
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "o2switch_redirect" "fixture" {
  domain      = %q
  source      = %q
  destination = %q
  type        = "temporary"
  www_mode    = "without"
  wildcard    = true
}

data "o2switch_redirect" "test" {
  domain = o2switch_redirect.fixture.domain
  source = o2switch_redirect.fixture.source
}
`, domain, source, destination),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"domain",
						domain,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"source",
						source,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"destination",
						destination,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"type",
						cpanelredirect.TypeTemporary,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"www_mode",
						cpanelredirect.WWWModeWithout,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"wildcard",
						"true",
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"status_code",
						"302",
					),
					resource.TestCheckResourceAttrSet(
						"data.o2switch_redirect.test",
						"document_root",
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_redirect.test",
						"kind",
						"rewrite",
					),
					testAccCheckRedirectExists(cpanelredirect.Definition{
						Domain:      domain,
						Source:      source,
						Destination: destination,
						Type:        cpanelredirect.TypeTemporary,
						WWWMode:     cpanelredirect.WWWModeWithout,
						Wildcard:    true,
					}),
				),
			},
		},
	})
}
