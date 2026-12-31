package main

import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"strings"
	"testing"
)

func TestProtectedLimit(t *testing.T) {
	ctx := context.Background()
	name := "api-XXXXXXXXXXXX"
	k := keyLimit{api: fake(t, func(op string, _ map[string]any) string {
		if op != "/v3/api_keys/view" {
			t.Fatal("unexpected mutation")
		}
		return `{"data":[{"username":"api-XXXXXXXXXXXX","status":"allowed","sending_status":"allowed","endpoints":["/email/send"],"custom_ratelimit":true,"custom_ratelimit_value":10,"custom_ratelimit_period":"1 day"}]}`
	})}
	var schema resource.SchemaResponse
	k.Schema(ctx, resource.SchemaRequest{}, &schema)
	imp := resource.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema}}
	if d := imp.State.Set(ctx, limitState{}); d.HasError() {
		t.Fatal(d)
	}
	k.ImportState(ctx, resource.ImportStateRequest{ID: fingerprint(name)}, &imp)
	if imp.Diagnostics.HasError() {
		t.Fatal(imp.Diagnostics)
	}
	read := resource.ReadResponse{State: imp.State}
	k.Read(ctx, resource.ReadRequest{State: imp.State}, &read)
	if read.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics)
	}
	var s limitState
	if d := read.State.Get(ctx, &s); d.HasError() || s.Value.ValueInt64() != 10 || s.Period.ValueString() != "1 day" {
		t.Fatal(d, s)
	}
	s.Value = types.Int64Value(12)
	plan := tfsdk.Plan{Schema: schema.Schema}
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	t.Setenv("SMTP2GO_IMPORT_KEY", "api-"+strings.Repeat("Y", 32))
	var update resource.UpdateResponse
	k.Update(ctx, resource.UpdateRequest{State: read.State, Plan: plan}, &update)
	if !update.Diagnostics.HasError() {
		t.Fatal("accepted wrong key")
	}
	k.Delete(ctx, resource.DeleteRequest{State: read.State}, &resource.DeleteResponse{})
}
