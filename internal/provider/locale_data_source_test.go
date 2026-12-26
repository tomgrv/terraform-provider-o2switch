package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	cpanellocale "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/locale"
)

func TestAccLocaleDataSource(t *testing.T) {
	current, _ := testAccLocalePair(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
data "o2switch_locale" "current" {}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"account",
						cpanellocale.AccountIdentity,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"locale",
						current.Code,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"name",
						current.Name,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"local_name",
						current.LocalName,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"direction",
						current.Direction,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_locale.current",
						"encoding",
						current.Encoding,
					),
				),
			},
		},
	})
}
