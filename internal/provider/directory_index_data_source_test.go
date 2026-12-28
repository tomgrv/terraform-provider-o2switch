package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	cpaneldirectoryindex "github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/directoryindex"
)

func TestAccDirectoryIndexDataSource(t *testing.T) {
	directory := testAccDirectoryIndexDirectory("datasource")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			testAccCreateDirectory(t, directory)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckDirectoryIndexesDestroyed(
			directory,
		),
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "o2switch_directory_index" "fixture" {
  directory = %q
  type      = %q
}

data "o2switch_directory_index" "test" {
  directory = o2switch_directory_index.fixture.directory
}
`, directory, cpaneldirectoryindex.IndexTypeDisabled),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.o2switch_directory_index.test",
						"directory",
						directory,
					),
					resource.TestCheckResourceAttr(
						"data.o2switch_directory_index.test",
						"type",
						cpaneldirectoryindex.IndexTypeDisabled,
					),
					resource.TestCheckResourceAttrSet(
						"data.o2switch_directory_index.test",
						"absolute_directory",
					),
					testAccCheckDirectoryIndexExists(
						cpaneldirectoryindex.Definition{
							Directory: directory,
							Type:      cpaneldirectoryindex.IndexTypeDisabled,
						},
					),
				),
			},
		},
	})
}
