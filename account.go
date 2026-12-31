package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

type accountInventory struct{ api *client }

func (i *accountInventory) Configure(_ context.Context, q datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if q.ProviderData != nil {
		i.api = q.ProviderData.(*client)
	}
}
func (*accountInventory) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_account_inventory"
}
func (*accountInventory) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	count := schema.Int64Attribute{Computed: true}
	r.Schema.Attributes = map[string]schema.Attribute{
		"sender_mode": schema.StringAttribute{Computed: true}, "recipients_enabled": schema.BoolAttribute{Computed: true},
		"allowed_senders": count, "allowed_recipients": count, "ip_auth": count, "ip_pools": count, "single_senders": count, "templates": count, "subaccounts": count,
	}
}

type accountCounts struct {
	Mode       string `tfsdk:"sender_mode"`
	Enabled    bool   `tfsdk:"recipients_enabled"`
	Senders    int64  `tfsdk:"allowed_senders"`
	Recipients int64  `tfsdk:"allowed_recipients"`
	IPs        int64  `tfsdk:"ip_auth"`
	Pools      int64  `tfsdk:"ip_pools"`
	Singles    int64  `tfsdk:"single_senders"`
	Templates  int64  `tfsdk:"templates"`
	Accounts   int64  `tfsdk:"subaccounts"`
}

func (i *accountInventory) Read(ctx context.Context, _ datasource.ReadRequest, r *datasource.ReadResponse) {
	var s accountCounts
	if err := i.api.counts(ctx, &s); err != nil {
		r.Diagnostics.AddError("Cannot read account inventory", err.Error())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, s)...)
}

// Discard bodies, addresses and account identifiers. Search results expose the total across pages.
func (c *client) counts(ctx context.Context, s *accountCounts) error {
	for _, item := range []struct {
		op, field string
		out       *int64
	}{
		{"allowed_senders/view", "allowed_senders", &s.Senders}, {"allowed_recipients/view", "allowed_recipients", &s.Recipients},
		{"dedicated_ips/view", "ip_pools", &s.Pools}, {"single_sender_emails/view", "senders", &s.Singles},
		{"template/search", "total_count", &s.Templates}, {"subaccounts/search", "total_count", &s.Accounts},
	} {
		var data map[string]json.RawMessage
		if err := c.request(ctx, item.op, map[string]any{}, &data); err != nil {
			return err
		}
		invalid := errors.New("invalid inventory response for " + item.op)
		raw := data[item.field]
		if len(raw) == 0 || data["error"] != nil || data["error_code"] != nil {
			return invalid
		}
		if item.field == "total_count" {
			if string(raw) == "null" || json.Unmarshal(raw, item.out) != nil || *item.out < 0 {
				return invalid
			}
			continue
		}
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || rows == nil && item.field != "senders" {
			return invalid
		}
		*item.out = int64(len(rows))
		switch item.field {
		case "allowed_senders":
			if json.Unmarshal(data["mode"], &s.Mode) != nil || s.Mode == "" {
				return invalid
			}
		case "allowed_recipients":
			if string(data["enabled"]) == "null" || json.Unmarshal(data["enabled"], &s.Enabled) != nil {
				return invalid
			}
		}
	}
	var ips []json.RawMessage
	if err := c.request(ctx, "ip_auth/view", map[string]any{}, &ips); err != nil {
		return err
	}
	s.IPs = int64(len(ips))
	return nil
}
