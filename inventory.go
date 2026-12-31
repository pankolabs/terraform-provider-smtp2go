package main

import (
	"context"
	"errors"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type inventory struct {
	api         *client
	permissions bool
}

func (i *inventory) Configure(_ context.Context, q datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if q.ProviderData != nil {
		i.api = q.ProviderData.(*client)
	}
}
func (i *inventory) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_api_keys"
	if i.permissions {
		r.TypeName = q.ProviderTypeName + "_permissions"
	}
}

func (i *inventory) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	endpoints := schema.SetAttribute{Computed: true, ElementType: types.StringType}
	if i.permissions {
		r.Schema.Attributes = map[string]schema.Attribute{"endpoints": endpoints}
		return
	}
	r.Schema.Attributes = map[string]schema.Attribute{
		"keys": schema.MapNestedAttribute{Computed: true, Sensitive: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"status":                  schema.StringAttribute{Computed: true},
			"sending_status":          schema.StringAttribute{Computed: true},
			"endpoints":               endpoints,
			"custom_ratelimit":        schema.BoolAttribute{Computed: true},
			"custom_ratelimit_value":  schema.Int64Attribute{Computed: true},
			"custom_ratelimit_period": schema.StringAttribute{Computed: true},
			"open_tracking_enabled":   schema.BoolAttribute{Computed: true},
			"click_tracking_enabled":  schema.BoolAttribute{Computed: true},
			"feedback_enabled":        schema.BoolAttribute{Computed: true},
		}}},
	}
}

// Allowlist metadata. Neither credentials nor free-form fields belong in state.
type keyInfo struct {
	Status    string   `json:"status" tfsdk:"status"`
	Sending   string   `json:"sending_status" tfsdk:"sending_status"`
	Endpoints []string `json:"endpoints" tfsdk:"endpoints"`
	Limited   *bool    `json:"custom_ratelimit" tfsdk:"custom_ratelimit"`
	Limit     *int64   `json:"custom_ratelimit_value" tfsdk:"custom_ratelimit_value"`
	Period    *string  `json:"custom_ratelimit_period" tfsdk:"custom_ratelimit_period"`
	Opens     *bool    `json:"open_tracking_enabled" tfsdk:"open_tracking_enabled"`
	Clicks    *bool    `json:"click_tracking_enabled" tfsdk:"click_tracking_enabled"`
	Feedback  *bool    `json:"feedback_enabled" tfsdk:"feedback_enabled"`
}

var username = regexp.MustCompile(`^api-[a-zA-Z0-9]{12}$`)

func (c *client) keys(ctx context.Context) (map[string]keyInfo, error) {
	var rows []struct {
		Username string `json:"username"`
		keyInfo
	}
	if err := c.request(ctx, "api_keys/view", map[string]any{}, &rows); err != nil {
		return nil, err
	}
	keys := make(map[string]keyInfo, len(rows))
	for _, row := range rows {
		if _, exists := keys[row.Username]; exists || !username.MatchString(row.Username) || row.Status == "" || row.Sending == "" || row.Endpoints == nil {
			return nil, errors.New("invalid or duplicate API key metadata")
		}
		keys[row.Username] = row.keyInfo
	}
	return keys, nil
}

func (i *inventory) Read(ctx context.Context, _ datasource.ReadRequest, r *datasource.ReadResponse) {
	if i.permissions {
		var endpoints []string
		if err := i.api.request(ctx, "api_keys/permissions", map[string]any{}, &endpoints); err != nil {
			r.Diagnostics.AddError("Cannot read API permissions", err.Error())
			return
		}
		r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("endpoints"), endpoints)...)
		return
	}
	keys, err := i.api.keys(ctx)
	if err != nil {
		r.Diagnostics.AddError("Cannot read API key metadata", err.Error())
		return
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("keys"), keys)...)
}
