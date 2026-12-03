package boolplanmodifier_test

import (
	"context"
	"testing"

	"github.com/gravitee-io/terraform-provider-apim/internal/planmodifiers/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A cut of the MCP proxy: MCP plans in a list, each with an OAuth2 security, and a studio block.

type testOAuth2 struct {
	RequireSubscription types.Bool `tfsdk:"require_subscription"`
}

type testSecurity struct {
	OAuth2 *testOAuth2 `tfsdk:"oauth2"`
}

type testMcpPlan struct {
	Name     types.String  `tfsdk:"name"`
	Security *testSecurity `tfsdk:"security"`
}

type testStudio struct {
	FilterToolsList types.Bool `tfsdk:"filter_tools_list"`
}

type testProxy struct {
	Plans  []testMcpPlan `tfsdk:"plans"`
	Studio *testStudio   `tfsdk:"studio"`
}

var testSchema = schema.Schema{
	Attributes: map[string]schema.Attribute{
		"plans": schema.ListNestedAttribute{
			Optional: true,
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"name": schema.StringAttribute{Optional: true},
				"security": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
					"oauth2": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
						"require_subscription": schema.BoolAttribute{Optional: true, Computed: true},
					}},
				}},
			}},
		},
		"studio": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
			"filter_tools_list": schema.BoolAttribute{Optional: true, Computed: true},
		}},
	},
}

func requireSubscriptionAt(index int) path.Path {
	return path.Root("plans").AtListIndex(index).AtName("security").AtName("oauth2").AtName("require_subscription")
}

var filterToolsList = path.Root("studio").AtName("filter_tools_list")

func oauth2Plan(name string, requireSubscription types.Bool) testMcpPlan {
	return testMcpPlan{
		Name:     types.StringValue(name),
		Security: &testSecurity{OAuth2: &testOAuth2{RequireSubscription: requireSubscription}},
	}
}

func apiKeyPlan(name string) testMcpPlan {
	return testMcpPlan{Name: types.StringValue(name), Security: &testSecurity{}}
}

func data(t *testing.T, proxy *testProxy) tfsdk.State {
	t.Helper()
	state := tfsdk.State{Schema: testSchema}
	if proxy == nil {
		state.Raw = tftypes.NewValue(testSchema.Type().TerraformType(context.Background()), nil)
		return state
	}
	if diags := state.Set(context.Background(), proxy); diags.HasError() {
		t.Fatalf("building the data: %s", diags.Errors())
	}
	return state
}

// run plans the flag at path. config is the HCL, plan the Terraform plan as the framework hands it to the modifier,
// state the stored proxy (nil on create). It returns the planned value.
func run(t *testing.T, at path.Path, config, plan testProxy, state *testProxy) types.Bool {
	t.Helper()
	ctx := context.Background()

	configData, planData, stateData := data(t, &config), data(t, &plan), data(t, state)
	var configured, planned, stored types.Bool
	configData.GetAttribute(ctx, at, &configured)
	planData.GetAttribute(ctx, at, &planned)
	stateData.GetAttribute(ctx, at, &stored)

	resp := &planmodifier.BoolResponse{PlanValue: planned}
	boolplanmodifier.KeepStoredValue().PlanModifyBool(ctx, planmodifier.BoolRequest{
		Path:        at,
		Config:      tfsdk.Config{Schema: testSchema, Raw: configData.Raw},
		Plan:        tfsdk.Plan{Schema: testSchema, Raw: planData.Raw},
		State:       stateData,
		ConfigValue: configured,
		PlanValue:   planned,
		StateValue:  stored,
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %s", resp.Diagnostics.Errors())
	}
	return resp.PlanValue
}

func TestKeepStoredValue_McpPlans(t *testing.T) {
	t.Parallel()

	unset, unknown := types.BoolNull(), types.BoolUnknown()

	testCases := map[string]struct {
		config   []testMcpPlan
		plan     []testMcpPlan
		state    *testProxy
		at       int
		expected types.Bool
	}{
		"same MCP plan, false stored - keeps false": {
			config:   []testMcpPlan{oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(false))}},
			expected: types.BoolValue(false),
		},
		"same MCP plan, true stored (set in the console) - keeps true": {
			config:   []testMcpPlan{oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))}},
			expected: types.BoolValue(true),
		},
		"same MCP plan, nothing stored (APIM 4.13) - keeps null": {
			config:   []testMcpPlan{oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", unset)}},
			expected: unset,
		},
		"MCP plan added before it - the new one stays unknown": {
			config:   []testMcpPlan{oauth2Plan("admin", unset), oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("admin", unknown), oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))}},
			at:       0,
			expected: unknown,
		},
		"MCP plan added before it - it keeps its own value": {
			config:   []testMcpPlan{oauth2Plan("admin", unset), oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("admin", unknown), oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))}},
			at:       1,
			expected: types.BoolValue(true),
		},
		"MCP plan renamed - stays unknown": {
			config:   []testMcpPlan{oauth2Plan("bearer", unset)},
			plan:     []testMcpPlan{oauth2Plan("bearer", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))}},
			expected: unknown,
		},
		"MCP plan switched from API key to OAuth2 - stays unknown": {
			config:   []testMcpPlan{oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("tokens", unknown)},
			state:    &testProxy{Plans: []testMcpPlan{apiKeyPlan("tokens")}},
			expected: unknown,
		},
		"declared in the HCL - left as planned": {
			config:   []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))},
			plan:     []testMcpPlan{oauth2Plan("tokens", types.BoolValue(true))},
			state:    &testProxy{Plans: []testMcpPlan{oauth2Plan("tokens", types.BoolValue(false))}},
			expected: types.BoolValue(true),
		},
		"create - stays unknown": {
			config:   []testMcpPlan{oauth2Plan("tokens", unset)},
			plan:     []testMcpPlan{oauth2Plan("tokens", unknown)},
			expected: unknown,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			planned := run(t, requireSubscriptionAt(tc.at), testProxy{Plans: tc.config}, testProxy{Plans: tc.plan}, tc.state)
			if !planned.Equal(tc.expected) {
				t.Fatalf("expected %s, got %s", tc.expected, planned)
			}
		})
	}
}

func TestKeepStoredValue_Studio(t *testing.T) {
	t.Parallel()

	declared := testProxy{Studio: &testStudio{FilterToolsList: types.BoolNull()}}
	planned := testProxy{Studio: &testStudio{FilterToolsList: types.BoolUnknown()}}

	testCases := map[string]struct {
		state    *testProxy
		expected types.Bool
	}{
		"studio stored - keeps its value": {
			state:    &testProxy{Studio: &testStudio{FilterToolsList: types.BoolValue(true)}},
			expected: types.BoolValue(true),
		},
		"no studio stored (a proxy becoming a studio) - stays unknown": {
			state:    &testProxy{},
			expected: types.BoolUnknown(),
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := run(t, filterToolsList, declared, planned, tc.state)
			if !got.Equal(tc.expected) {
				t.Fatalf("expected %s, got %s", tc.expected, got)
			}
		})
	}
}
