package boolplanmodifier

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// KeepStoredValue returns a plan modifier for a computed flag without a default, left out of the configuration: it
// plans the value the state holds instead of an unknown one.
//
// The framework marks such a flag unknown whenever anything else in the resource differs from the state, even a
// difference another plan modifier then removes. The provider leaves an unknown flag out of the request, so the flag
// shows "(known after apply)" and a refresh never plans nothing. Keeping the stored value also sends it back as is,
// rather than letting the platform reset it to its default.
//
// Inside a list, the item is matched with the state by its `name`, not by its position: an item added before it
// would otherwise take the flag of another item. A new item, or an object the state does not hold (an OAuth2
// security replacing an API key), stays unknown for the platform to decide.
func KeepStoredValue() planmodifier.Bool {
	return keepStoredValue{}
}

type keepStoredValue struct{}

func (m keepStoredValue) Description(_ context.Context) string {
	return "When left out of the configuration, keeps the value the state holds for the same item, matched by name in a list."
}

func (m keepStoredValue) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m keepStoredValue) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if !req.ConfigValue.IsNull() || !req.PlanValue.IsUnknown() || req.State.Raw.IsNull() {
		return
	}
	stored, found := storedPath(ctx, req)
	if !found {
		return
	}

	var holder types.Object
	if diags := req.State.GetAttribute(ctx, stored.ParentPath(), &holder); diags.HasError() || holder.IsNull() || holder.IsUnknown() {
		return
	}
	var value types.Bool
	if diags := req.State.GetAttribute(ctx, stored, &value); diags.HasError() || value.IsUnknown() {
		return
	}
	resp.PlanValue = value
}

// storedPath returns the path of the flag in the state: the same path, with the nearest list item replaced by the
// state's item of the same name.
func storedPath(ctx context.Context, req planmodifier.BoolRequest) (path.Path, bool) {
	item, relative := nearestListItem(req.Path)
	if len(item.Steps()) == 0 {
		return req.Path, true
	}

	var name types.String
	if diags := req.Plan.GetAttribute(ctx, item.AtName("name"), &name); diags.HasError() || name.IsNull() || name.IsUnknown() {
		return path.Empty(), false
	}

	list := item.ParentPath()
	var items types.List
	if diags := req.State.GetAttribute(ctx, list, &items); diags.HasError() || items.IsNull() || items.IsUnknown() {
		return path.Empty(), false
	}
	for i := range items.Elements() {
		var storedName types.String
		if diags := req.State.GetAttribute(ctx, list.AtListIndex(i).AtName("name"), &storedName); diags.HasError() {
			continue
		}
		if storedName.Equal(name) {
			return at(list.AtListIndex(i), relative), true
		}
	}
	return path.Empty(), false
}

// nearestListItem splits the path at its last list item: the item's path, and the attribute names below it. The item
// path is empty when the path crosses no list.
func nearestListItem(p path.Path) (path.Path, []string) {
	var relative []string
	for at := p; len(at.Steps()) > 0; at = at.ParentPath() {
		step, _ := at.Steps().LastStep()
		switch step := step.(type) {
		case path.PathStepElementKeyInt:
			return at, relative
		case path.PathStepAttributeName:
			relative = append([]string{string(step)}, relative...)
		}
	}
	return path.Empty(), relative
}

func at(base path.Path, names []string) path.Path {
	for _, name := range names {
		base = base.AtName(name)
	}
	return base
}
