package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type smtpUser struct{ api *client }

func (u *smtpUser) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if q.ProviderData != nil {
		u.api = q.ProviderData.(*client)
	}
}
func (*smtpUser) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_smtp_user"
}
func (*smtpUser) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	off := schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)}
	flag := schema.BoolAttribute{Optional: true, Computed: true}
	r.Schema.Attributes = map[string]schema.Attribute{
		"username":                schema.StringAttribute{Required: true, Sensitive: true},
		"manager_username":        schema.StringAttribute{Computed: true, Sensitive: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"password_env":            schema.StringAttribute{Optional: true},
		"allow_update":            off,
		"allow_destroy":           off,
		"status":                  schema.StringAttribute{Optional: true, Computed: true},
		"open_tracking_enabled":   flag,
		"click_tracking_enabled":  flag,
		"feedback_enabled":        flag,
		"archive_enabled":         flag,
		"sending_allowed":         schema.BoolAttribute{Computed: true},
		"custom_ratelimit":        schema.BoolAttribute{Computed: true},
		"custom_ratelimit_value":  schema.Int64Attribute{Computed: true},
		"custom_ratelimit_period": schema.StringAttribute{Computed: true},
	}
}

type smtpState struct {
	Username    types.String `tfsdk:"username"`
	Manager     types.String `tfsdk:"manager_username"`
	PasswordEnv types.String `tfsdk:"password_env"`
	Update      types.Bool   `tfsdk:"allow_update"`
	Destroy     types.Bool   `tfsdk:"allow_destroy"`
	Status      types.String `tfsdk:"status"`
	Opens       types.Bool   `tfsdk:"open_tracking_enabled"`
	Clicks      types.Bool   `tfsdk:"click_tracking_enabled"`
	Feedback    types.Bool   `tfsdk:"feedback_enabled"`
	Archive     types.Bool   `tfsdk:"archive_enabled"`
	Sending     types.Bool   `tfsdk:"sending_allowed"`
	Limited     types.Bool   `tfsdk:"custom_ratelimit"`
	Limit       types.Int64  `tfsdk:"custom_ratelimit_value"`
	Period      types.String `tfsdk:"custom_ratelimit_period"`
}

func (s *smtpState) refresh(info smtpInfo) {
	s.Status = types.StringValue(info.Status)
	s.Opens = types.BoolPointerValue(info.Opens)
	s.Clicks = types.BoolPointerValue(info.Clicks)
	s.Feedback = types.BoolPointerValue(info.Feedback)
	s.Archive = types.BoolPointerValue(info.Archive)
	s.Sending = types.BoolPointerValue(info.Sending)
	s.Limited = types.BoolPointerValue(info.Limited)
	s.Limit = types.Int64PointerValue(info.Limit)
	s.Period = types.StringPointerValue(info.Period)
}

func (u *smtpUser) bind(s *smtpState, initial bool, d *diag.Diagnostics) {
	name := s.Username.ValueString()
	if name == "" || name != strings.TrimSpace(name) || !fullKey.MatchString(u.api.key) {
		d.AddError("Invalid SMTP user identity", "Check the username and provider credential.")
		return
	}
	manager := types.StringValue(u.api.key[:16])
	if !initial && !manager.Equal(s.Manager) {
		d.AddError("Provider credential changed", "Verify the account and reimport the SMTP user with the new credential.")
		return
	}
	s.Manager = manager
}

func (u *smtpUser) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	s := smtpState{Username: types.StringValue(q.ID), Update: types.BoolValue(false), Destroy: types.BoolValue(false)}
	u.bind(&s, true, &r.Diagnostics)
	if !r.Diagnostics.HasError() {
		r.Diagnostics.Append(r.State.Set(ctx, s)...)
	}
}

func (u *smtpUser) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var s smtpState
	r.Diagnostics.Append(q.State.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	u.bind(&s, false, &r.Diagnostics)
	if r.Diagnostics.HasError() {
		return
	}
	users, _, err := u.api.smtpInventory(ctx, "", "")
	if err != nil {
		r.Diagnostics.AddError("Cannot read SMTP user", err.Error())
		return
	}
	info, ok := users[s.Username.ValueString()]
	if !ok {
		r.State.RemoveResource(ctx)
		return
	}
	s.refresh(info)
	r.Diagnostics.Append(r.State.Set(ctx, s)...)
}

func (s smtpState) changes(old smtpState) map[string]any {
	p := map[string]any{}
	if !s.Status.IsUnknown() && !s.Status.IsNull() && !s.Status.Equal(old.Status) {
		p["status"] = s.Status.ValueString()
	}
	for name, pair := range map[string][2]types.Bool{
		"open_tracking_enabled":  {s.Opens, old.Opens},
		"click_tracking_enabled": {s.Clicks, old.Clicks},
		"feedback_enabled":       {s.Feedback, old.Feedback},
		"archive_enabled":        {s.Archive, old.Archive},
	} {
		if !pair[0].IsNull() && !pair[0].IsUnknown() && !pair[0].Equal(pair[1]) {
			p[name] = pair[0].ValueBool()
		}
	}
	return p
}

var smtpPasswordEnv = regexp.MustCompile(`^SMTP2GO_SMTP_PASSWORD_[A-Z0-9_]+$`)

func (u *smtpUser) write(ctx context.Context, old *smtpState, s smtpState, state *tfsdk.State, d *diag.Diagnostics) {
	create := old == nil
	if create {
		u.bind(&s, true, d)
		old = &smtpState{}
	} else {
		u.bind(old, false, d)
		if !s.Username.Equal(old.Username) {
			d.AddError("Immutable SMTP username", "Import the intended user separately.")
		}
		s.Manager = old.Manager
	}
	if d.HasError() {
		return
	}
	if !s.PasswordEnv.IsNull() && !smtpPasswordEnv.MatchString(s.PasswordEnv.ValueString()) {
		d.AddError("Invalid password reference", "Use an environment variable named SMTP2GO_SMTP_PASSWORD_<NAME>.")
		return
	}
	params := s.changes(*old)
	mutate := create || len(params) > 0
	if !create && mutate && !s.Update.ValueBool() {
		d.AddError("SMTP user is protected", "Set allow_update to true before changing SMTP settings.")
		return
	}
	if status, ok := params["status"]; ok && status != "allowed" && status != "blocked" && status != "sandbox" {
		d.AddError("Invalid SMTP status", "Use allowed, blocked or sandbox.")
		return
	}
	name := s.Username.ValueString()
	password := ""
	if mutate {
		password = os.Getenv(s.PasswordEnv.ValueString())
		if strings.TrimSpace(password) == "" || password == u.api.key {
			d.AddError("Missing SMTP password", "Set password_env to the name of a populated, dedicated SMTP password variable.")
			return
		}
	}
	users, matched, err := u.api.smtpInventory(ctx, name, password)
	if err != nil {
		d.AddError("Cannot check SMTP user", err.Error())
		return
	}
	info, exists := users[name]
	if create {
		for other := range users {
			if strings.EqualFold(other, name) {
				d.AddError("SMTP user already exists", "Import the existing username.")
				return
			}
		}
	} else if !exists {
		d.AddError("Missing SMTP user", "Refresh the account before making changes.")
		return
	} else if mutate && !matched {
		d.AddError("Cannot verify current SMTP password", "The API must return the current password and it must match the environment variable before editing.")
		return
	}
	if mutate {
		method, op := http.MethodPatch, "users/smtp/edit"
		if create {
			method, op = http.MethodPost, "users/smtp/add"
		}
		params["username"] = name
		params["email_password"] = password
		var result json.RawMessage
		if err := u.api.do(ctx, method, op, params, &result); err != nil {
			d.AddError("Cannot save SMTP user", err.Error()+". Check the account before retrying.")
			return
		}
		users, matched, err = u.api.smtpInventory(ctx, name, password)
		info, exists = users[name]
		if create && !matched {
			// Some accounts only disclose the password once, on creation.
			var added struct {
				Results []struct {
					Username string `json:"username"`
					Password string `json:"email_password"`
				} `json:"results"`
			}
			matched = json.Unmarshal(result, &added) == nil && len(added.Results) == 1 && added.Results[0].Username == name && added.Results[0].Password == password
		}
		if err != nil || !exists || !matched {
			d.AddError("Cannot verify SMTP user", "Check the username and password in the account before retrying.")
			return
		}
	}
	desired := s
	s.refresh(info)
	d.Append(state.Set(ctx, s)...)
	if len(desired.changes(s)) > 0 {
		d.AddError("SMTP settings differ", "Refresh the account and verify settings before retrying.")
	}
}

func (u *smtpUser) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var s smtpState
	r.Diagnostics.Append(q.Plan.Get(ctx, &s)...)
	if !r.Diagnostics.HasError() {
		u.write(ctx, nil, s, &r.State, &r.Diagnostics)
	}
}

func (u *smtpUser) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var old, s smtpState
	r.Diagnostics.Append(q.State.Get(ctx, &old)...)
	r.Diagnostics.Append(q.Plan.Get(ctx, &s)...)
	if !r.Diagnostics.HasError() {
		u.write(ctx, &old, s, &r.State, &r.Diagnostics)
	}
}

func (u *smtpUser) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var s smtpState
	r.Diagnostics.Append(q.State.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	u.bind(&s, false, &r.Diagnostics)
	if !s.Destroy.ValueBool() {
		r.Diagnostics.AddError("SMTP user is protected", "Apply allow_destroy = true before removing this resource.")
	}
	if r.Diagnostics.HasError() {
		return
	}
	name := s.Username.ValueString()
	users, _, err := u.api.smtpInventory(ctx, "", "")
	if err != nil {
		r.Diagnostics.AddError("Cannot check SMTP user", err.Error())
		return
	}
	if _, exists := users[name]; !exists {
		return
	}
	if err := u.api.request(ctx, "users/smtp/remove", map[string]any{"username": name}, nil); err != nil {
		r.Diagnostics.AddError("Cannot delete SMTP user", err.Error())
		return
	}
	users, _, err = u.api.smtpInventory(ctx, "", "")
	if _, exists := users[name]; exists || err != nil {
		r.Diagnostics.AddError("Cannot verify SMTP user deletion", "Check the account before retrying.")
	}
}
