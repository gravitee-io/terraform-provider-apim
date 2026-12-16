package boolvalidators

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// TrueOrUnset refuses false for a flag the platform reports only when it is true:
// a configured false would come back unset, and the apply would fail with an
// inconsistent result.
func TrueOrUnset() validator.Bool {
	return trueOrUnset{}
}

type trueOrUnset struct{}

func (trueOrUnset) Description(context.Context) string {
	return "must be true or left unset"
}

func (v trueOrUnset) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (trueOrUnset) ValidateBool(_ context.Context, req validator.BoolRequest, resp *validator.BoolResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueBool() {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
		"Set this flag to true or leave it unset: the platform does not report false.")
}
