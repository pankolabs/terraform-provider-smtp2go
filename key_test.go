package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	manager := "api-" + strings.Repeat("M", 32)
	child := "api-" + strings.Repeat("C", 32)
	var schema resource.SchemaResponse
	k := apiKey{}
	k.Schema(ctx, resource.SchemaRequest{}, &schema)
	if !schema.Schema.Attributes["api_key"].IsSensitive() {
		t.Fatal("credential must be sensitive")
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	endpoints, _ := types.SetValueFrom(ctx, types.StringType, []string{"/domain/view"})
	s := keyState{Description: types.StringValue("fixture"), Endpoints: endpoints, Status: types.StringValue("allowed"), Opens: types.BoolValue(false), Clicks: types.BoolValue(false), Feedback: types.BoolValue(false)}
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	var exists, ignorePatch bool
	status := "allowed"
	k.api = &client{key: manager, http: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		var data any
		row := map[string]any{"username": child[:16], "description": "fixture", "status": status, "sending_status": "blocked", "endpoints": []string{"/domain/view"}}
		switch req.URL.Path {
		case "/v3/api_keys/add":
			exists = true
			data = map[string]string{"api_key": child}
		case "/v3/api_keys/view":
			if body["id"] == child && exists {
				data = []any{row}
			} else {
				rows := []any{map[string]any{"username": manager[:16], "status": "allowed", "sending_status": "blocked", "endpoints": []string{"/api_keys/view"}}}
				if exists {
					rows = append(rows, row)
				}
				data = rows
			}
		case "/v3/api_keys/edit":
			if len(body) != 2 || body["id"] != child || body["status"] != "blocked" || req.Method != http.MethodPatch {
				t.Fatal("unexpected patch")
			}
			if !ignorePatch {
				status = "blocked"
			}
			data = row
		case "/v3/api_keys/remove":
			if body["id"] != child || !exists {
				t.Fatal("unexpected delete")
			}
			exists = false
			return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
		default:
			t.Fatal("unknown operation")
		}
		b, _ := json.Marshal(map[string]any{"data": data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}}
	created := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
	k.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	if created.Diagnostics.HasError() {
		t.Fatal(created.Diagnostics)
	}
	if d := created.State.Get(ctx, &s); d.HasError() || s.Token.ValueString() != child {
		t.Fatal("missing key")
	}
	s.Status = types.StringValue("blocked")
	if d := plan.Set(ctx, s); d.HasError() {
		t.Fatal(d)
	}
	for _, ignorePatch = range []bool{true, false} {
		updated := resource.UpdateResponse{State: created.State}
		k.Update(ctx, resource.UpdateRequest{State: created.State, Plan: plan}, &updated)
		if updated.Diagnostics.HasError() != ignorePatch {
			t.Fatal("update must verify the live status")
		}
	}
	deleted := resource.DeleteResponse{}
	k.Delete(ctx, resource.DeleteRequest{State: created.State}, &deleted)
	if exists || deleted.Diagnostics.HasError() {
		t.Fatal(deleted.Diagnostics)
	}
	s.Token = types.StringValue(manager)
	s.Username = types.StringValue(manager[:16])
	if k.validID(s) {
		t.Fatal("must never manage own key")
	}
}

func TestKeyResponse(t *testing.T) {
	token := "api-" + strings.Repeat("a", 32)
	for _, raw := range []string{`{"api_key":"` + token + `"}`, `[{"api_key":"` + token + `"}]`} {
		if v, err := createdToken([]byte(raw)); err != nil || v != token {
			t.Fatal("missing credential")
		}
	}
	if _, err := createdToken([]byte(`{"api_key":"masked"}`)); err == nil {
		t.Fatal("accepted a masked key")
	}
	if successful([]byte(`[{"error":"denied"}]`)) {
		t.Fatal("accepted an API error")
	}
}
