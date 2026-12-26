package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccSubdomainDataSource(t *testing.T) {
	domain := testAccSubdomain(t, "datasource")
	documentRoot := testAccDomainDocumentRoot("sub-datasource")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSubdomainsDestroyed(domain),
		Steps: []resource.TestStep{
			{
				Config: testAccSubdomainDataSourceConfig(domain, documentRoot),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_subdomain.test",
						"domain",
						domain,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_subdomain.test",
						"document_root",
						documentRoot,
					),
					resource.TestCheckResourceAttrSet(
						"data.o2switch_subdomain.test",
						"subdomain",
					),
					resource.TestCheckResourceAttrSet(
						"data.o2switch_subdomain.test",
						"root_domain",
					),
					testAccCheckSubdomainExists(domain, documentRoot),
				),
			},
		},
	})
}

func testAccSubdomainDataSourceConfig(domain, documentRoot string) string {
	return providerConfig + fmt.Sprintf(`
resource "o2switch_subdomain" "fixture" {
  domain               = %q
  document_root        = %q
  delete_document_root = false
}

data "o2switch_subdomain" "test" {
  domain = o2switch_subdomain.fixture.domain
}
`, domain, documentRoot)
}
