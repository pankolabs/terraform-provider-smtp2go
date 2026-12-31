package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type apiKey struct{ api *client }

func (k *apiKey) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if q.ProviderData != nil {
		k.api = q.ProviderData.(*client)
	}
}
func (*apiKey) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_api_key"
}
func (*apiKey) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	stable := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	off := schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false)}
	r.Schema.Attributes = map[string]schema.Attribute{
		"api_key":                 schema.StringAttribute{Computed: true, Sensitive: true, PlanModifiers: stable},
		"manager_username":        schema.StringAttribute{Computed: true, Sensitive: true, PlanModifiers: stable},
		"username":                schema.StringAttribute{Computed: true, PlanModifiers: stable},
		"description":             schema.StringAttribute{Required: true},
		"endpoints":               schema.SetAttribute{Required: true, ElementType: types.StringType},
		"status":                  schema.StringAttribute{Required: true},
		"custom_ratelimit_value":  schema.Int64Attribute{Optional: true},
		"custom_ratelimit_period": schema.StringAttribute{Optional: true},
		"open_tracking_enabled":   off, "click_tracking_enabled": off, "feedback_enabled": off,
	}
}

type keyState struct {
	Manager     types.String `tfsdk:"manager_username"`
	Token       types.String `tfsdk:"api_key"`
	Username    types.String `tfsdk:"username"`
	Description types.String `tfsdk:"description"`
	Endpoints   types.Set    `tfsdk:"endpoints"`
	Status      types.String `tfsdk:"status"`
	Limit       types.Int64  `tfsdk:"custom_ratelimit_value"`
	Period      types.String `tfsdk:"custom_ratelimit_period"`
	Opens       types.Bool   `tfsdk:"open_tracking_enabled"`
	Clicks      types.Bool   `tfsdk:"click_tracking_enabled"`
	Feedback    types.Bool   `tfsdk:"feedback_enabled"`
}

var fullKey = regexp.MustCompile(`^api-[A-Za-z0-9]{32}$`)

func (k *apiKey) validID(s keyState) bool {
	token := s.Token.ValueString()
	return fullKey.MatchString(token) && token[:16] == s.Username.ValueString() && !strings.HasPrefix(k.api.key, token[:16])
}

func (s keyState) settings(ctx context.Context, d *diag.Diagnostics) map[string]any {
	var endpoints []string
	d.Append(s.Endpoints.ElementsAs(ctx, &endpoints, false)...)
	if len(endpoints) == 0 {
		d.AddError("Missing permissions", "Specify at least one API endpoint.")
	}
	for _, e := range endpoints {
		if e != "*" && (!strings.HasPrefix(e, "/") || strings.TrimSpace(e) != e) {
			d.AddError("Invalid permission", "Use a slash-prefixed endpoint or *.")
		}
	}
	switch s.Status.ValueString() {
	case "allowed", "blocked", "sandbox":
	default:
		d.AddError("Invalid status", "Use allowed, blocked or sandbox.")
	}
	if strings.TrimSpace(s.Description.ValueString()) == "" {
		d.AddError("Missing description", "Describe the purpose of the API key.")
	}
	p := map[string]any{"description": s.Description.ValueString(), "status": s.Status.ValueString(), "endpoints": endpoints,
		"open_tracking_enabled": s.Opens.ValueBool(), "click_tracking_enabled": s.Clicks.ValueBool(), "feedback_enabled": s.Feedback.ValueBool(), "custom_ratelimit": !s.Limit.IsNull()}
	if !s.Limit.IsNull() || !s.Period.IsNull() {
		if s.Limit.ValueInt64() <= 0 || strings.TrimSpace(s.Period.ValueString()) == "" {
			d.AddError("Invalid rate limit", "Provide a positive value and a period together.")
		}
		p["custom_ratelimit_value"] = s.Limit.ValueInt64()
		p["custom_ratelimit_period"] = s.Period.ValueString()
	}
	return p
}

func (k *apiKey) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var s keyState
	r.Diagnostics.Append(q.Plan.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	if !fullKey.MatchString(k.api.key) {
		r.Diagnostics.AddError("Invalid provider key", "Supply a full SMTP2GO credential.")
		return
	}
	p := s.settings(ctx, &r.Diagnostics)
	if r.Diagnostics.HasError() {
		return
	}
	var data json.RawMessage
	if err := k.api.request(ctx, "api_keys/add", p, &data); err != nil {
		r.Diagnostics.AddError("API key creation failed", err.Error()+". Check the account before retrying.")
		return
	}
	token, err := createdToken(data)
	if err != nil || token == k.api.key {
		r.Diagnostics.AddError("Cannot identify new API key", "Check the account before retrying. The API did not return a unique new credential.")
		return
	}
	s.Manager = types.StringValue(k.api.key[:16])
	s.Token = types.StringValue(token)
	s.Username = types.StringValue(token[:16])
	r.Diagnostics.Append(r.State.Set(ctx, s)...)
	k.verify(ctx, r.State, &r.Diagnostics)
}

func (k *apiKey) verify(ctx context.Context, want tfsdk.State, d *diag.Diagnostics) {
	if d.HasError() {
		return
	}
	got := resource.ReadResponse{State: want}
	k.Read(ctx, resource.ReadRequest{State: want}, &got)
	d.Append(got.Diagnostics...)
	if !d.HasError() && !got.State.Raw.Equal(want.Raw) {
		d.AddError("API key settings differ", "SMTP2GO did not confirm the requested settings. Refresh before retrying.")
	}
}

func (k *apiKey) confirmedAbsent(ctx context.Context, s keyState) bool {
	manager := s.Manager.ValueString()
	if !username.MatchString(manager) || !strings.HasPrefix(k.api.key, manager) {
		return false
	}
	keys, err := k.api.keys(ctx)
	_, ok := keys[manager]
	_, found := keys[s.Username.ValueString()]
	return err == nil && ok && !found
}

// Some accounts return an object while the published example wraps it in an array.
func createdToken(data []byte) (string, error) {
	type entry struct {
		Token string `json:"api_key"`
	}
	var one entry
	if json.Unmarshal(data, &one) != nil {
		var rows []entry
		if json.Unmarshal(data, &rows) == nil && len(rows) == 1 {
			one = rows[0]
		}
	}
	if !fullKey.MatchString(one.Token) {
		return "", errors.New("missing full credential")
	}
	return one.Token, nil
}

func (k *apiKey) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	s := keyState{Username: types.StringValue(q.ID), Token: types.StringValue(os.Getenv("SMTP2GO_IMPORT_KEY"))}
	if !k.validID(s) {
		r.Diagnostics.AddError("Invalid key import", "Import by username and supply the matching child credential via SMTP2GO_IMPORT_KEY.")
		return
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("api_key"), s.Token)...)
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("username"), s.Username)...)
}

func (k *apiKey) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var s keyState
	r.Diagnostics.Append(q.State.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	if !k.validID(s) {
		r.Diagnostics.AddError("Invalid API key identity", "Refusing to manage a mismatched key or the provider credential.")
		return
	}
	var rows []struct {
		keyInfo
		Username    string `json:"username"`
		Description string `json:"description"`
	}
	err := k.api.request(ctx, "api_keys/view", map[string]any{"id": s.Token.ValueString()}, &rows)
	if err != nil || len(rows) == 0 {
		// Never recreate a missing key just because the operator switched accounts.
		if k.confirmedAbsent(ctx, s) {
			r.State.RemoveResource(ctx)
			return
		}
		r.Diagnostics.AddError("Cannot refresh API key", "Verify the provider account and key permissions.")
		return
	}
	if len(rows) != 1 || rows[0].Username != s.Username.ValueString() || rows[0].Status == "" || rows[0].Endpoints == nil {
		r.Diagnostics.AddError("Cannot confirm API key identity", "Verify the account and credential before making changes.")
		return
	}
	if !fullKey.MatchString(k.api.key) {
		r.Diagnostics.AddError("Invalid provider key", "Supply a full SMTP2GO credential.")
		return
	}
	s.Manager = types.StringValue(k.api.key[:16])
	x := rows[0]
	s.Description = types.StringValue(x.Description)
	s.Status = types.StringValue(x.Status)
	var ds diag.Diagnostics
	s.Endpoints, ds = types.SetValueFrom(ctx, types.StringType, x.Endpoints)
	r.Diagnostics.Append(ds...)
	s.Limit = types.Int64Null()
	s.Period = types.StringNull()
	if x.Limited != nil && *x.Limited {
		if x.Limit == nil || x.Period == nil {
			r.Diagnostics.AddError("Incomplete rate limit", "Missing value or period.")
			return
		}
		s.Limit = types.Int64PointerValue(x.Limit)
		s.Period = types.StringPointerValue(x.Period)
	}
	flag := func(v *bool) types.Bool { return types.BoolValue(v != nil && *v) }
	s.Opens = flag(x.Opens)
	s.Clicks = flag(x.Clicks)
	s.Feedback = flag(x.Feedback)
	r.Diagnostics.Append(r.State.Set(ctx, s)...)
}

func (k *apiKey) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var old, next keyState
	r.Diagnostics.Append(q.State.Get(ctx, &old)...)
	r.Diagnostics.Append(q.Plan.Get(ctx, &next)...)
	if r.Diagnostics.HasError() {
		return
	}
	if !k.validID(old) || !old.Token.Equal(next.Token) || !old.Username.Equal(next.Username) {
		r.Diagnostics.AddError("Invalid API key identity", "Refusing to update this key.")
		return
	}
	p := next.settings(ctx, &r.Diagnostics)
	if r.Diagnostics.HasError() {
		return
	}
	if next.Endpoints.Equal(old.Endpoints) {
		delete(p, "endpoints")
	}
	if next.Description.Equal(old.Description) {
		delete(p, "description")
	}
	if next.Status.Equal(old.Status) {
		delete(p, "status")
	}
	if next.Opens.Equal(old.Opens) {
		delete(p, "open_tracking_enabled")
	}
	if next.Clicks.Equal(old.Clicks) {
		delete(p, "click_tracking_enabled")
	}
	if next.Feedback.Equal(old.Feedback) {
		delete(p, "feedback_enabled")
	}
	if next.Limit.Equal(old.Limit) && next.Period.Equal(old.Period) {
		delete(p, "custom_ratelimit")
		delete(p, "custom_ratelimit_value")
		delete(p, "custom_ratelimit_period")
	}
	p["id"] = old.Token.ValueString()
	var data json.RawMessage
	if err := k.api.do(ctx, http.MethodPatch, "api_keys/edit", p, &data); err != nil || !successful(data) {
		r.Diagnostics.AddError("API key update failed", "Check the API permissions and current settings before retrying.")
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, next)...)
	k.verify(ctx, r.State, &r.Diagnostics)
}

func successful(data []byte) bool {
	var obj map[string]any
	if json.Unmarshal(data, &obj) == nil {
		return obj != nil && obj["error"] == nil && obj["error_code"] == nil
	}
	var rows []json.RawMessage
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return false
	}
	for _, row := range rows {
		if !successful(row) {
			return false
		}
	}
	return true
}

func (k *apiKey) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var s keyState
	r.Diagnostics.Append(q.State.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	if !k.validID(s) || !username.MatchString(s.Manager.ValueString()) || !strings.HasPrefix(k.api.key, s.Manager.ValueString()) {
		r.Diagnostics.AddError("Invalid API key identity", "Refresh the resource with the correct provider credential before removal.")
		return
	}
	if err := k.api.request(ctx, "api_keys/remove", map[string]any{"id": s.Token.ValueString()}, nil); err != nil {
		r.Diagnostics.AddError("API key removal failed", "Verify the key in SMTP2GO before retrying.")
		return
	}
	if !k.confirmedAbsent(ctx, s) {
		r.Diagnostics.AddError("Cannot verify removal", "Refresh the key inventory before retrying.")
	}
}
