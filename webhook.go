package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type webhook struct{ api *client }
type webhooks struct{ api *client }

func (h *webhook) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if q.ProviderData != nil {
		h.api = q.ProviderData.(*client)
	}
}
func (h *webhooks) Configure(_ context.Context, q datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if q.ProviderData != nil {
		h.api = q.ProviderData.(*client)
	}
}
func (*webhook) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_webhook"
}
func (*webhooks) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_webhooks"
}

func (*webhook) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	set := schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Default: setdefault.StaticValue(types.SetValueMust(types.StringType, nil))}
	users := schema.SetAttribute{Required: true, Sensitive: true, ElementType: types.StringType}
	r.Schema.Attributes = map[string]schema.Attribute{
		"id":     schema.Int64Attribute{Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
		"url":    schema.StringAttribute{Required: true, Sensitive: true},
		"events": set, "sms_events": set, "headers": set, "usernames": users,
		"output_format": schema.StringAttribute{Required: true},
		"disabled":      schema.BoolAttribute{Computed: true, Optional: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}},
	}
}
func (*webhooks) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	r.Schema.Attributes = map[string]ds.Attribute{"hooks": ds.MapNestedAttribute{Computed: true, NestedObject: ds.NestedAttributeObject{Attributes: map[string]ds.Attribute{
		"output_format": ds.StringAttribute{Computed: true}, "disabled": ds.BoolAttribute{Computed: true},
	}}}}
}

type hookState struct {
	ID       types.Int64 `tfsdk:"id"`
	URL      string      `tfsdk:"url"`
	Events   []string    `tfsdk:"events"`
	SMS      []string    `tfsdk:"sms_events"`
	Headers  []string    `tfsdk:"headers"`
	Users    []string    `tfsdk:"usernames"`
	Format   string      `tfsdk:"output_format"`
	Disabled types.Bool  `tfsdk:"disabled"`
}
type hookStatus struct {
	Format   string `json:"output_format" tfsdk:"output_format"`
	Disabled *bool  `json:"disabled" tfsdk:"disabled"`
}

func (c *client) hooks(ctx context.Context) (map[int64]json.RawMessage, error) {
	var rows []json.RawMessage
	if err := c.request(ctx, "webhook/view", map[string]any{}, &rows); err != nil {
		return nil, err
	}
	hooks := make(map[int64]json.RawMessage, len(rows))
	for _, row := range rows {
		var id struct {
			ID int64 `json:"id"`
		}
		if json.Unmarshal(row, &id) != nil || id.ID <= 0 || hooks[id.ID] != nil {
			return nil, errors.New("invalid or duplicate webhook ID")
		}
		hooks[id.ID] = row
	}
	return hooks, nil
}

func (h *webhooks) Read(ctx context.Context, _ datasource.ReadRequest, r *datasource.ReadResponse) {
	rows, err := h.api.hooks(ctx)
	if err != nil {
		r.Diagnostics.AddError("Cannot list webhooks", err.Error())
		return
	}
	out := make(map[string]hookStatus, len(rows))
	for id, row := range rows {
		var status hookStatus
		if json.Unmarshal(row, &status) != nil || status.Disabled == nil || (status.Format != "form" && status.Format != "json") {
			r.Diagnostics.AddError("Invalid webhook response", "Expected a format and disabled flag.")
			return
		}
		out[strconv.FormatInt(id, 10)] = status
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("hooks"), out)...)
}

// The only host the provider contacts is the SMTP2GO API.
func hookURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !validName(u.Host) || strings.ContainsAny(raw, "?#\\ \t\r\n") {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa", ".lan", ".onion"} {
		if strings.HasSuffix(u.Host, suffix) {
			return false
		}
	}
	return true
}

func (s hookState) valid() bool {
	return hookURL(s.URL) && (s.Format == "form" || s.Format == "json") && len(s.Events)+len(s.SMS) > 0
}

// Refuse to manage extensions (including authentication) that an edit could erase.
// SMTP2GO returns null for some empty arrays. A missing field is ambiguous.
func decodeHook(row json.RawMessage) (hookState, error) {
	var fields map[string]json.RawMessage
	var id int64
	var disabled bool
	s := hookState{}
	attributes := map[string]any{"id": &id, "url": &s.URL, "events": &s.Events, "sms_events": &s.SMS, "headers": &s.Headers, "usernames": &s.Users, "output_format": &s.Format, "disabled": &disabled}
	bad := errors.New("incomplete or unsupported webhook configuration")
	if json.Unmarshal(row, &fields) != nil {
		return s, bad
	}
	for key, target := range attributes {
		if json.Unmarshal(fields[key], target) != nil {
			return s, bad
		}
	}
	if id <= 0 || string(fields["disabled"]) == "null" || !s.valid() {
		return s, bad
	}
	for key, value := range fields {
		if _, ok := attributes[key]; ok {
			continue
		}
		switch key {
		case "custom_headers":
			if string(value) != "[]" && string(value) != "null" {
				return s, bad
			}
		case "auth_header_type", "auth_header_value":
			if string(value) != `""` && string(value) != "null" {
				return s, bad
			}
		default:
			return s, bad
		}
	}
	s.ID = types.Int64Value(id)
	s.Disabled = types.BoolValue(disabled)
	for _, set := range []*[]string{&s.Events, &s.SMS, &s.Headers, &s.Users} {
		if *set == nil {
			*set = []string{}
		}
	}
	return s, nil
}
func (h *webhook) lookup(ctx context.Context, id int64, d *diag.Diagnostics) *hookState {
	rows, err := h.api.hooks(ctx)
	if err != nil {
		d.AddError("Cannot list webhooks", err.Error())
		return nil
	}
	if rows[id] == nil {
		return nil
	}
	s, err := decodeHook(rows[id])
	if err != nil {
		d.AddError("Cannot manage webhook", err.Error())
		return nil
	}
	return &s
}

// A saved plan may predate a change to sender filters or the destination.
func (h *webhook) unchanged(ctx context.Context, id int64, prior tfsdk.State, d *diag.Diagnostics) bool {
	current := h.lookup(ctx, id, d)
	if current == nil {
		return false
	}
	fresh := tfsdk.State{Schema: prior.Schema}
	d.Append(fresh.Set(ctx, current)...)
	if d.HasError() {
		return false
	}
	if !fresh.Raw.Equal(prior.Raw) {
		d.AddError("Webhook changed since planning", "Refresh the webhook and review a new plan.")
		return false
	}
	return true
}

func (h *webhook) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var id int64
	r.Diagnostics.Append(q.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if r.Diagnostics.HasError() {
		return
	}
	if id <= 0 {
		r.Diagnostics.AddError("Invalid webhook ID", "Import the numeric ID.")
		return
	}
	s := h.lookup(ctx, id, &r.Diagnostics)
	if r.Diagnostics.HasError() {
		return
	}
	if s == nil {
		r.State.RemoveResource(ctx)
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, s)...)
}
func (h *webhook) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(q.ID, 10, 64)
	if err != nil || id <= 0 {
		r.Diagnostics.AddError("Invalid webhook ID", "Use the numeric webhook ID.")
		return
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("id"), id)...)
}
func (h *webhook) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	h.write(ctx, q.Plan, nil, &r.State, &r.Diagnostics)
}
func (h *webhook) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	h.write(ctx, q.Plan, &q.State, &r.State, &r.Diagnostics)
}
func (h *webhook) write(ctx context.Context, plan tfsdk.Plan, prior *tfsdk.State, state *tfsdk.State, d *diag.Diagnostics) {
	var s hookState
	d.Append(plan.Get(ctx, &s)...)
	if d.HasError() {
		return
	}
	if s.Users == nil {
		d.AddError("Missing sender filter", "Provide usernames explicitly. An empty set includes all senders.")
		return
	}
	if !s.valid() {
		d.AddError("Invalid webhook", "Provide an HTTPS DNS URL without credentials, port, query or fragment, at least one event and format json or form.")
		return
	}
	p := map[string]any{"url": s.URL, "events": s.Events, "sms_events": s.SMS, "headers": s.Headers, "usernames": s.Users, "output_format": s.Format}
	op := "webhook/add"
	if prior != nil {
		var id int64
		d.Append(prior.GetAttribute(ctx, path.Root("id"), &id)...)
		if d.HasError() {
			return
		}
		if id <= 0 || id != s.ID.ValueInt64() || !h.unchanged(ctx, id, *prior, d) {
			d.AddError("Cannot update webhook", "Refresh the webhook before retrying.")
			return
		}
		op = "webhook/edit"
		p["id"] = id
		if !s.Disabled.IsUnknown() && !s.Disabled.IsNull() {
			p["disabled"] = s.Disabled.ValueBool()
		}
	} else if s.Disabled.ValueBool() {
		d.AddError("Cannot create a disabled webhook", "SMTP2GO creates active webhooks. Set disabled only on an existing webhook.")
		return
	}
	var result struct {
		ID int64 `json:"id"`
	}
	if err := h.api.request(ctx, op, p, &result); err != nil {
		d.AddError("Webhook write failed", err.Error()+". Check the account before retrying.")
		return
	}
	if result.ID <= 0 || prior != nil && result.ID != s.ID.ValueInt64() {
		d.AddError("Invalid webhook response", "Check the account before retrying.")
		return
	}
	if prior == nil {
		d.Append(state.SetAttribute(ctx, path.Root("id"), result.ID)...)
	}
	current := h.lookup(ctx, result.ID, d)
	if current == nil {
		d.AddError("Cannot verify webhook", "Check the account before retrying.")
		return
	}
	d.Append(state.Set(ctx, current)...)
}
func (h *webhook) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var id int64
	r.Diagnostics.Append(q.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if id <= 0 {
		r.Diagnostics.AddError("Invalid webhook ID", "Import the numeric ID.")
		return
	}
	if r.Diagnostics.HasError() || !h.unchanged(ctx, id, q.State, &r.Diagnostics) {
		return
	}
	var result struct {
		ID int64 `json:"id"`
	}
	if err := h.api.request(ctx, "webhook/remove", map[string]any{"id": id}, &result); err != nil {
		r.Diagnostics.AddError("Webhook removal failed", err.Error())
		return
	}
	if result.ID != id || h.lookup(ctx, id, &r.Diagnostics) != nil {
		r.Diagnostics.AddError("Cannot verify webhook removal", "Check the account before retrying.")
	}
}
