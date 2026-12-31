package main

import (
	"context"
	"testing"
)

func TestCounts(t *testing.T) {
	replies := map[string]string{"allowed_senders/view": `{"mode":"disabled","allowed_senders":[]}`, "allowed_recipients/view": `{"enabled":false,"allowed_recipients":["example"]}`, "single_sender_emails/view": `{"senders":null}`, "ip_auth/view": "[]", "dedicated_ips/view": `{"ip_pools":[]}`, "template/search": `{"total_count":53,"templates":[]}`, "subaccounts/search": `{"total_count":1}`}
	c := fake(t, func(op string, _ map[string]any) string { return `{"data":` + replies[op[len("/v3/"):]] + `}` })
	var s accountCounts
	if err := c.counts(context.Background(), &s); err != nil || s != (accountCounts{Mode: "disabled", Recipients: 1, Templates: 53, Accounts: 1}) {
		t.Fatal(err, s)
	}
	replies["allowed_recipients/view"] = `{"allowed_recipients":[]}`
	if c.counts(context.Background(), &s) == nil {
		t.Fatal("missing enabled flag")
	}
}
