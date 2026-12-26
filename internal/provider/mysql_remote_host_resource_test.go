package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	testAccMySQLRemoteHostPrimary     = "198.51.100.247"
	testAccMySQLRemoteHostReplacement = "198.51.100.246"
)

func TestAccMySQLRemoteHostResource(t *testing.T) {
	const resourceName = "o2switch_mysql_remote_host.test"

	testAccRegisterArtifact(testAccMySQLRemoteHostPrimary)
	testAccRegisterArtifact(testAccMySQLRemoteHostReplacement)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckMySQLRemoteHostsDestroyed(
			testAccMySQLRemoteHostPrimary,
			testAccMySQLRemoteHostReplacement,
		),
		Steps: []resource.TestStep{
			{
				Config: testAccMySQLRemoteHostResourceConfig(
					testAccMySQLRemoteHostPrimary,
					"terraform-provider-o2switch primary",
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						resourceName,
						"host",
						testAccMySQLRemoteHostPrimary,
					),
					resource.TestCheckResourceAttr(
						resourceName,
						"note",
						"terraform-provider-o2switch primary",
					),
					testAccCheckMySQLRemoteHostExists(
						testAccMySQLRemoteHostPrimary,
						"terraform-provider-o2switch primary",
					),
				),
			},
			{
				ResourceName:                         resourceName,
				ImportStateId:                        testAccMySQLRemoteHostPrimary,
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "host",
			},
			{
				Config: testAccMySQLRemoteHostResourceConfig(
					testAccMySQLRemoteHostPrimary,
					"terraform-provider-o2switch replacement note",
				),
				Check: testAccCheckMySQLRemoteHostExists(
					testAccMySQLRemoteHostPrimary,
					"terraform-provider-o2switch replacement note",
				),
			},
			{
				Config: testAccMySQLRemoteHostResourceConfig(
					testAccMySQLRemoteHostReplacement,
					"terraform-provider-o2switch replacement host",
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckMySQLRemoteHostExists(
						testAccMySQLRemoteHostReplacement,
						"terraform-provider-o2switch replacement host",
					),
					testAccCheckMySQLRemoteHostsDestroyed(
						testAccMySQLRemoteHostPrimary,
					),
				),
			},
			{
				PreConfig: func() {
					testAccDeleteMySQLRemoteHost(
						t,
						testAccMySQLRemoteHostReplacement,
					)
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: testAccMySQLRemoteHostResourceConfig(
					testAccMySQLRemoteHostReplacement,
					"terraform-provider-o2switch replacement host",
				),
				Check: testAccCheckMySQLRemoteHostExists(
					testAccMySQLRemoteHostReplacement,
					"terraform-provider-o2switch replacement host",
				),
			},
		},
	})
}

func testAccMySQLRemoteHostResourceConfig(host, note string) string {
	return providerConfig + fmt.Sprintf(`
resource "o2switch_mysql_remote_host" "test" {
  host = %q
  note = %q
}
`, host, note)
}
