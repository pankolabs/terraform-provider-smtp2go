package main

import (
	"context"
	"encoding/json"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fake(t *testing.T, reply func(string, map[string]any) string) *client {
	return &client{"test-only", &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Smtp2go-Api-Key") != "test-only" || r.Method != "POST" || r.URL.Host != "api.smtp2go.com" {
			t.Fatal("incorrect request")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		data := reply(strings.TrimPrefix(r.URL.Path, "/v3/domain/"), body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}}
}

func TestLifecycle(t *testing.T) {
	const name = "example.com"
	var calls []string
	c := fake(t, func(op string, body map[string]any) string {
		calls = append(calls, op)
		if op != "view" && body["domain"] != name {
			t.Fatal("wrong domain")
		}
		if op == "add" && body["auto_verify"] != false {
			t.Fatal("premature verification")
		}
		if (op == "verify" || op == "add") && body["requisition_ssl"] != false {
			t.Fatal("unexpected certificate")
		}
		if op == "view" {
			return `{"data":{"domains":[{"domain":{"fulldomain":"example.com","dkim_selector":"key","dkim_expected":"dkim.example.net","rpath_selector":"bounce","rpath_expected":"return.example.net","dkim_verified":true,"rpath_verified":true}}]}}`
		}
		return `{"data":{"domains":[]}}`
	})
	ctx := context.Background()
	if _, err := c.post(ctx, "add", name); err != nil {
		t.Fatal(err)
	}
	d, err := c.lookup(ctx, name)
	if err != nil || d == nil {
		t.Fatal(err)
	}
	if d.state(name) != (state{name, "key._domainkey.example.com", "dkim.example.net", "bounce.example.com", "return.example.net", true}) {
		t.Fatal("incorrect DNS attributes")
	}
	d.ReturnVerified = false
	if d.verified() {
		t.Fatal("partial verification")
	}
	if err = c.verify(ctx, name); err != nil {
		t.Fatal(err)
	}
	if _, err = c.post(ctx, "remove", name); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "add,view,verify,view,remove" {
		t.Fatal(calls)
	}
}

func TestFailedReadIsNotDeletion(t *testing.T) {
	for _, response := range []string{`{"data":{"error":"test-only"}}`, `{"data":{}}`, `{"data":{"domains":[{}]}}`, "test-only"} {
		c := fake(t, func(string, map[string]any) string { return response })
		if _, err := c.lookup(context.Background(), "example.com"); err == nil || strings.Contains(err.Error(), "test-only") {
			t.Fatal("expected sanitized error")
		}
	}
	c := fake(t, func(string, map[string]any) string { return `{"data":{"domains":[]}}` })
	if d, err := c.lookup(context.Background(), "example.com"); d != nil || err != nil {
		t.Fatal("expected missing domain")
	}
}

func TestNames(t *testing.T) {
	if !validName("mail.example.com") {
		t.Fatal("valid domain rejected")
	}
	for _, name := range []string{"", "*.example.com", "https://example.com", "-bad.com", "example.com.", strings.Repeat("a", 64) + ".com"} {
		if validName(name) {
			t.Fatal(name)
		}
	}
}

func TestInventoryState(t *testing.T) {
	const row = `{"username":"api-EXAMPLE12345","api_key":"never-persist","description":"never-persist","status":"allowed","sending_status":"allowed","endpoints":["/email/send"],"custom_ratelimit":true,"custom_ratelimit_value":10,"custom_ratelimit_period":"1 day"}`
	for _, tc := range []struct {
		permissions bool
		route, data string
	}{
		{false, "/v3/api_keys/view", "[" + row + "]"},
		{true, "/v3/api_keys/permissions", `["/domain/view"]`},
	} {
		i := inventory{permissions: tc.permissions, api: fake(t, func(op string, body map[string]any) string {
			if op != tc.route || len(body) != 0 {
				t.Fatal("unexpected request")
			}
			return `{"data":` + tc.data + `}`
		})}
		var schema datasource.SchemaResponse
		ctx := context.Background()
		i.Schema(ctx, datasource.SchemaRequest{}, &schema)
		var r datasource.ReadResponse
		r.State.Schema = schema.Schema
		r.State.Raw = tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)
		i.Read(ctx, datasource.ReadRequest{}, &r)
		if r.Diagnostics.HasError() {
			t.Fatal(r.Diagnostics)
		}
		state := r.State.Raw.String()
		if strings.Contains(state, "never-persist") || !strings.Contains(state, map[bool]string{true: "/domain/view", false: "/email/send"}[tc.permissions]) {
			t.Fatal("invalid state")
		}
	}
	for _, bad := range []string{"[" + row + "," + row + "]", "null", `{"error":"never-persist"}`, "[" + strings.Replace(row, "EXAMPLE12345", "EXAMPLE12345never-persist", 1) + "]"} {
		c := fake(t, func(string, map[string]any) string { return `{"data":` + bad + `}` })
		if _, err := c.keys(context.Background()); err == nil || strings.Contains(err.Error(), "never-persist") {
			t.Fatal("expected sanitized error")
		}
	}
}
