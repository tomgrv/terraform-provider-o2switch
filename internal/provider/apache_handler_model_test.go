package provider

import (
	"testing"

	"github.com/tomgrv/terraform-provider-o2switch/internal/cpanel/apachehandler"
)

func TestApacheHandlerToDataSourceModel(t *testing.T) {
	t.Parallel()

	model := apacheHandlerToDataSourceModel(
		apachehandler.Handler{
			Extension: ".foo",
			Handler:   "example-handler",
			Origin:    "user",
		},
	)
	if model.Extension.ValueString() != ".foo" ||
		model.Handler.ValueString() != "example-handler" ||
		model.Origin.ValueString() != "user" {
		t.Fatalf("model = %#v", model)
	}
}
