package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testAccMySQLRemoteHostDataSource = "198.51.100.245"

func TestAccMySQLRemoteHostDataSource(t *testing.T) {
	testAccRegisterArtifact(testAccMySQLRemoteHostDataSource)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckMySQLRemoteHostsDestroyed(
			testAccMySQLRemoteHostDataSource,
		),
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "o2switch_mysql_remote_host" "fixture" {
  host = "198.51.100.245"
  note = "terraform-provider-o2switch data source"
}

data "o2switch_mysql_remote_host" "test" {
  host = o2switch_mysql_remote_host.fixture.host
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_mysql_remote_host.test",
						"host",
						testAccMySQLRemoteHostDataSource,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_mysql_remote_host.test",
						"note",
						"terraform-provider-o2switch data source",
					),
					testAccCheckMySQLRemoteHostExists(
						testAccMySQLRemoteHostDataSource,
						"terraform-provider-o2switch data source",
					),
				),
			},
		},
	})
}
