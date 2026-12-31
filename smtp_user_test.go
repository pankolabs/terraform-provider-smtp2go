package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSMTPUser(t *testing.T) {
	ctx := context.Background()
	const env = "SMTP2GO_SMTP_PASSWORD_TEST"
	const name = "fixture@example.com"
	secret := strings.Repeat("synthetic", 3)
	row := map[string]any{"username": name, "status": "allowed", "email_password": secret, "description": secret, "sending_allowed": true, "custom_ratelimit": false}
	exists := true
	ignorePatch := false
	edits, deletes, creates := 0, 0, 0
	api := &client{key: "api-" + strings.Repeat("A", 32), http: &http.Client{Transport: smtpTransport(func(req *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		rows := []any{}
		switch req.URL.Path {
		case "/v3/users/smtp/view":
			if len(body) > 0 {
				t.Fatal("unexpected view arguments")
			}
			if exists {
				rows = append(rows, row)
			}
		case "/v3/users/smtp/edit":
			if req.Method != "PATCH" || len(body) != 2 || body["username"] != name || body["status"] != "blocked" && body["status"] != "sandbox" {
				t.Fatal("unexpected PATCH")
			}
			edits++
			if !ignorePatch {
				row["status"] = body["status"]
			}
		case "/v3/users/smtp/remove":
			if len(body) != 1 || body["username"] != name {
				t.Fatal("unexpected remove")
			}
			deletes++
			exists = false
		case "/v3/users/smtp/add":
			if exists || body["username"] != name || body["email_password"] != secret {
				t.Fatal("unexpected create")
			}
			creates++
			exists = true
			rows = append(rows, body)
		default:
			t.Fatal("unexpected endpoint")
		}
		b, _ := json.Marshal(map[string]any{"data": map[string]any{"results": rows}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}}
	inv := smtpUsers{api}
	var ds datasource.SchemaResponse
	inv.Schema(ctx, datasource.SchemaRequest{}, &ds)
	read := datasource.ReadResponse{State: tfsdk.State{Schema: ds.Schema}}
	if d := read.State.Set(ctx, struct {
		Users map[string]smtpInfo `tfsdk:"users"`
	}{}); d.HasError() {
		t.Fatal(d)
	}
	inv.Read(ctx, datasource.ReadRequest{}, &read)
	if read.Diagnostics.HasError() || !ds.Schema.Attributes["users"].IsSensitive() || strings.Contains(read.State.Raw.String(), secret) || !strings.Contains(read.State.Raw.String(), name) {
		t.Fatal("unsafe inventory", read.Diagnostics)
	}
	u := smtpUser{api}
	var schema resource.SchemaResponse
	u.Schema(ctx, resource.SchemaRequest{}, &schema)
	imported := resource.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema}}
	u.ImportState(ctx, resource.ImportStateRequest{ID: name}, &imported)
	if imported.Diagnostics.HasError() {
		t.Fatal(imported.Diagnostics)
	}
	refreshed := resource.ReadResponse{State: imported.State}
	u.Read(ctx, resource.ReadRequest{State: imported.State}, &refreshed)
	if refreshed.Diagnostics.HasError() || strings.Contains(refreshed.State.Raw.String(), secret) {
		t.Fatal("unsafe import", refreshed.Diagnostics)
	}
	state := refreshed.State
	var s smtpState
	if d := state.Get(ctx, &s); d.HasError() || s.Update.ValueBool() || s.Destroy.ValueBool() {
		t.Fatal("unprotected import", d)
	}
	removed := resource.DeleteResponse{}
	u.Delete(ctx, resource.DeleteRequest{State: state}, &removed)
	if !removed.Diagnostics.HasError() || deletes != 0 {
		t.Fatal("unguarded delete")
	}
	plan := tfsdk.Plan{Schema: schema.Schema}
	update := func(wantErr bool) {
		t.Helper()
		if d := plan.Set(ctx, s); d.HasError() {
			t.Fatal(d)
		}
		r := resource.UpdateResponse{State: state}
		u.Update(ctx, resource.UpdateRequest{State: state, Plan: plan}, &r)
		if r.Diagnostics.HasError() != wantErr || strings.Contains(r.State.Raw.String(), secret) {
			t.Fatal("unexpected update", r.Diagnostics)
		}
		if !wantErr {
			state = r.State
		}
	}
	s.Status = types.StringValue("blocked")
	delete(row, "email_password")
	update(true)
	if edits != 0 {
		t.Fatal("unguarded edit")
	}
	s.Update = types.BoolValue(true)
	update(false)
	s.PasswordEnv = types.StringValue(env)
	t.Setenv(env, secret)
	s.Destroy = types.BoolValue(true)
	update(false)
	if edits != 1 {
		t.Fatal("local change edited remote user")
	}
	s.Status = types.StringValue("sandbox")
	ignorePatch = true
	update(true)
	ignorePatch = false
	update(false)
	if edits != 3 {
		t.Fatal("missing settings-only edit")
	}
	removed = resource.DeleteResponse{}
	u.Delete(ctx, resource.DeleteRequest{State: state}, &removed)
	if removed.Diagnostics.HasError() || deletes != 1 {
		t.Fatal("delete failed", removed.Diagnostics)
	}
	delete(row, "email_password")
	created := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
	u.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	if created.Diagnostics.HasError() || creates != 1 || strings.Contains(created.State.Raw.String(), secret) {
		t.Fatal("unsafe creation", created.Diagnostics)
	}
}

type smtpTransport func(*http.Request) (*http.Response, error)

func (f smtpTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
