package main

import (
	"context"
	"encoding/json"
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
