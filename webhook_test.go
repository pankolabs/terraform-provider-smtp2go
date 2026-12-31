package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestWebhookLifecycle(t *testing.T) {
	ctx := context.Background()
	var row map[string]any
	h := webhook{api: fake(t, func(op string, p map[string]any) string {
		var data any
		switch op {
		case "/v3/webhook/add":
			if p["disabled"] != nil || p["id"] != nil || p["url"] != "https://example.com/events" {
				t.Fatal("bad create")
			}
			row = p
			row["disabled"] = false
			row["id"] = float64(3)
			row["sms_events"] = nil
			row["custom_headers"] = []string{}
			data = row
		case "/v3/webhook/view":
			data = []any{}
			if row != nil {
				data = []any{row}
			}
		case "/v3/webhook/edit":
			if p["id"] != float64(3) || p["disabled"] != true || p["url"] != row["url"] || p["headers"] == nil {
				t.Fatal("bad update")
			}
			row = p
			data = row
		case "/v3/webhook/remove":
			if p["id"] != float64(3) || len(p) != 1 {
				t.Fatal("bad remove")
			}
			data = row
			row = nil
		default:
			t.Fatal(op)
		}
		out, _ := json.Marshal(map[string]any{"data": data})
		return string(out)
	})}
	var schema resource.SchemaResponse
	h.Schema(ctx, resource.SchemaRequest{}, &schema)
	if !schema.Schema.Attributes["usernames"].IsRequired() {
		t.Fatal("sender scope must be explicit")
	}
	if !schema.Schema.Attributes["url"].IsSensitive() {
		t.Fatal("URL must be sensitive")
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	s := hookState{URL: "https://example.com/events", Format: "json", Events: []string{"spam"}, Users: []string{"sender"}, Headers: []string{}, SMS: []string{}, ID: types.Int64Unknown(), Disabled: types.BoolUnknown()}
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	create := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)}}
	h.Create(ctx, resource.CreateRequest{Plan: plan}, &create)
	if create.Diagnostics.HasError() {
		t.Fatal(create.Diagnostics)
	}
	if d := create.State.Get(ctx, &s); d.HasError() || s.ID.ValueInt64() != 3 || s.SMS == nil {
		t.Fatal(d)
	}
	imp := resource.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema, Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)}}
	h.ImportState(ctx, resource.ImportStateRequest{ID: "3"}, &imp)
	if imp.Diagnostics.HasError() {
		t.Fatal(imp.Diagnostics)
	}
	read := resource.ReadResponse{State: imp.State}
	h.Read(ctx, resource.ReadRequest{State: imp.State}, &read)
	if read.Diagnostics.HasError() || !read.State.Raw.Equal(create.State.Raw) {
		t.Fatal(read.Diagnostics)
	}
	s.Users = nil
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	missing := resource.UpdateResponse{State: read.State}
	h.Update(ctx, resource.UpdateRequest{State: read.State, Plan: plan}, &missing)
	if !missing.Diagnostics.HasError() || row["usernames"].([]any)[0] != "sender" {
		t.Fatal("missing usernames broadened sender access")
	}
	s.Users = []string{"sender"}
	s.Disabled = types.BoolValue(true)
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	update := resource.UpdateResponse{State: create.State}
	h.Update(ctx, resource.UpdateRequest{State: create.State, Plan: plan}, &update)
	if update.Diagnostics.HasError() || row["disabled"] != true {
		t.Fatal(update.Diagnostics)
	}
	row["auth_header_value"] = "SECRET"
	list := webhooks{api: h.api}
	var ds datasource.SchemaResponse
	list.Schema(ctx, datasource.SchemaRequest{}, &ds)
	inventory := datasource.ReadResponse{State: tfsdk.State{Schema: ds.Schema, Raw: tftypes.NewValue(ds.Schema.Type().TerraformType(ctx), nil)}}
	list.Read(ctx, datasource.ReadRequest{}, &inventory)
	if inventory.Diagnostics.HasError() || strings.Contains(inventory.State.Raw.String(), "SECRET") || strings.Contains(inventory.State.Raw.String(), "example.com") {
		t.Fatal("unsafe inventory", inventory.Diagnostics)
	}
	for _, key := range []string{"auth_header_value", "custom_headers", "unsupported", "usernames"} {
		row[key] = "SECRET"
		blocked := resource.DeleteResponse{}
		h.Delete(ctx, resource.DeleteRequest{State: update.State}, &blocked)
		if !blocked.Diagnostics.HasError() || strings.Contains(blocked.Diagnostics[0].Detail(), "SECRET") || row == nil {
			t.Fatal("unsafe delete")
		}
		delete(row, key)
	}
	row["usernames"] = []string{"sender"}
	del := resource.DeleteResponse{}
	h.Delete(ctx, resource.DeleteRequest{State: update.State}, &del)
	if del.Diagnostics.HasError() || row != nil {
		t.Fatal(del.Diagnostics)
	}
	h.Read(ctx, resource.ReadRequest{State: update.State}, &read)
	if read.Diagnostics.HasError() || !read.State.Raw.IsNull() {
		t.Fatal("expected removal")
	}
}
func TestWebhookSafety(t *testing.T) {
	for _, raw := range []string{"http://example.com", "https://user:pass@example.com", "https://example.com?token=x", "https://example.com#x", "https://localhost", "https://foo.local", "https://127.0.0.1", "https://[::1]", "https://example.com:80", "https://foo.internal", "https://example.com\\@host.com"} {
		if hookURL(raw) {
			t.Fatal(raw)
		}
	}
	for _, body := range []string{`{"data":[{"id":1},{"id":1}]}`, `{"data":[{}]}`, `{"data":{"error":"SECRET"}}`} {
		c := fake(t, func(string, map[string]any) string { return body })
		if _, err := c.hooks(context.Background()); err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("unsafe inventory response")
		}
	}
}
