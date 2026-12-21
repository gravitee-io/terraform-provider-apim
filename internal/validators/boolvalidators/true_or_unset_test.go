package boolvalidators_test

import (
	"context"
	"testing"

	"github.com/gravitee-io/terraform-provider-apim/internal/validators/boolvalidators"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTrueOrUnset(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value   types.Bool
		refused bool
	}{
		"unset":   {value: types.BoolNull()},
		"unknown": {value: types.BoolUnknown()},
		"true":    {value: types.BoolValue(true)},
		"false":   {value: types.BoolValue(false), refused: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := validator.BoolRequest{Path: path.Root("flag"), ConfigValue: test.value}
			resp := &validator.BoolResponse{}

			boolvalidators.TrueOrUnset().ValidateBool(context.Background(), req, resp)

			if resp.Diagnostics.HasError() != test.refused {
				t.Errorf("refused = %v, want %v: %v", resp.Diagnostics.HasError(), test.refused, resp.Diagnostics)
			}
		})
	}
}
