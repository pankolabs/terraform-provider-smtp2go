package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type keyLimit struct{ api *client }

func (k *keyLimit) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if q.ProviderData != nil {
		k.api = q.ProviderData.(*client)
	}
}
func (*keyLimit) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_api_key_limit"
}
func (*keyLimit) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema.Attributes = map[string]schema.Attribute{
		"fingerprint": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"value":       schema.Int64Attribute{Optional: true},
		"period":      schema.StringAttribute{Optional: true},
	}
}

type limitState struct {
	ID     types.String `tfsdk:"fingerprint"`
	Value  types.Int64  `tfsdk:"value"`
	Period types.String `tfsdk:"period"`
}

func fingerprint(name string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(name))) }

var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

func (*keyLimit) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	if !digestPattern.MatchString(q.ID) {
		r.Diagnostics.AddError("Invalid fingerprint", "Use sha256 of the API username.")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("fingerprint"), q, r)
}
func (*keyLimit) Create(_ context.Context, _ resource.CreateRequest, r *resource.CreateResponse) {
	r.Diagnostics.AddError("Import required", "Import the existing key limit by username fingerprint.")
}

// Removing the binding leaves both the credential and its limit intact.
func (*keyLimit) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}
func (k *keyLimit) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var s limitState
	r.Diagnostics.Append(q.State.Get(ctx, &s)...)
	if r.Diagnostics.HasError() {
		return
	}
	keys, err := k.api.keys(ctx)
	if err != nil {
		r.Diagnostics.AddError("Cannot read limits", err.Error())
		return
	}
	for name, x := range keys {
		if fingerprint(name) != s.ID.ValueString() {
			continue
		}
		s.Value = types.Int64Null()
		s.Period = types.StringNull()
		if x.Limited != nil && *x.Limited {
			if x.Limit == nil || *x.Limit <= 0 || x.Period == nil || *x.Period == "" {
				r.Diagnostics.AddError("Incomplete API key limit", "Check the account limits.")
				return
			}
			s.Value = types.Int64Value(*x.Limit)
			s.Period = types.StringValue(*x.Period)
		}
		r.Diagnostics.Append(r.State.Set(ctx, s)...)
		return
	}
	r.Diagnostics.AddError("Key not found", "Verify the account and username fingerprint before removing this binding.")
}
func (k *keyLimit) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var old, next limitState
	r.Diagnostics.Append(q.State.Get(ctx, &old)...)
	r.Diagnostics.Append(q.Plan.Get(ctx, &next)...)
	if r.Diagnostics.HasError() {
		return
	}
	token := os.Getenv("SMTP2GO_IMPORT_KEY")
	if !fullKey.MatchString(token) || strings.HasPrefix(k.api.key, token[:16]) || !old.ID.Equal(next.ID) || fingerprint(token[:16]) != next.ID.ValueString() {
		r.Diagnostics.AddError("Key mismatch", "Set SMTP2GO_IMPORT_KEY to the full child credential for this fingerprint.")
		return
	}
	if next.Value.ValueInt64() <= 0 || strings.TrimSpace(next.Period.ValueString()) == "" {
		r.Diagnostics.AddError("Invalid limit", "Specify a positive value and period. Removing a cap is unsupported.")
		return
	}
	current := resource.ReadResponse{State: q.State}
	k.Read(ctx, resource.ReadRequest{State: q.State}, &current)
	if current.Diagnostics.HasError() || !current.State.Raw.Equal(q.State.Raw) {
		r.Diagnostics.AddError("Cannot confirm current limit", "Refresh before retrying.")
		return
	}
	payload := map[string]any{"id": token, "custom_ratelimit": true, "custom_ratelimit_value": next.Value.ValueInt64(), "custom_ratelimit_period": next.Period.ValueString()}
	var data json.RawMessage
	if err := k.api.do(ctx, http.MethodPatch, "api_keys/edit", payload, &data); err != nil || !successful(data) {
		r.Diagnostics.AddError("Limit update failed", "Check the credential and permissions.")
		return
	}
	k.Read(ctx, resource.ReadRequest{State: q.State}, &current)
	r.Diagnostics.Append(current.Diagnostics...)
	if !r.Diagnostics.HasError() {
		r.State = current.State
		if !current.State.Raw.Equal(q.Plan.Raw) {
			r.Diagnostics.AddError("Limit differs", "Refresh before retrying.")
		}
	}
}
