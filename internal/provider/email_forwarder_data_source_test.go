package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccEmailForwarderDataSource(t *testing.T) {
	address := testAccEmailForwarderAddress(t, "datasource")
	destination := testAccEmailForwarderDestination("datasource")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckEmailForwardersDestroyed(
			address,
			destination,
		),
		Steps: []resource.TestStep{
			{
				Config: testAccEmailForwarderDataSourceConfig(address, destination),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_email_forwarder.test",
						"address",
						address,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_email_forwarder.test",
						"destination",
						destination,
					),
					testAccCheckEmailForwarderExists(address, destination),
				),
			},
		},
	})
}

func testAccEmailForwarderDataSourceConfig(address, destination string) string {
	return providerConfig + fmt.Sprintf(`
resource "o2switch_email_forwarder" "fixture" {
  address     = %q
  destination = %q
}

data "o2switch_email_forwarder" "test" {
  address     = o2switch_email_forwarder.fixture.address
  destination = o2switch_email_forwarder.fixture.destination
}
`, address, destination)
}
