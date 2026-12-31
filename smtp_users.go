package main

import (
	"context"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

type smtpUsers struct{ api *client }

func (u *smtpUsers) Configure(_ context.Context, q datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if q.ProviderData != nil {
		u.api = q.ProviderData.(*client)
	}
}

func (*smtpUsers) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_smtp_users"
}

func (*smtpUsers) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	flag := schema.BoolAttribute{Computed: true}
	r.Schema.Attributes = map[string]schema.Attribute{
		"users": schema.MapNestedAttribute{Computed: true, Sensitive: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"status":                  schema.StringAttribute{Computed: true},
			"sending_allowed":         flag,
			"custom_ratelimit":        flag,
			"custom_ratelimit_value":  schema.Int64Attribute{Computed: true},
			"custom_ratelimit_period": schema.StringAttribute{Computed: true},
			"open_tracking_enabled":   flag,
			"click_tracking_enabled":  flag,
			"feedback_enabled":        flag,
			"archive_enabled":         flag,
		}}},
	}
}

type smtpInfo struct {
	Status   string  `json:"status" tfsdk:"status"`
	Sending  *bool   `json:"sending_allowed" tfsdk:"sending_allowed"`
	Limited  *bool   `json:"custom_ratelimit" tfsdk:"custom_ratelimit"`
	Limit    *int64  `json:"custom_ratelimit_value" tfsdk:"custom_ratelimit_value"`
	Period   *string `json:"custom_ratelimit_period" tfsdk:"custom_ratelimit_period"`
	Opens    *bool   `json:"open_tracking_enabled" tfsdk:"open_tracking_enabled"`
	Clicks   *bool   `json:"click_tracking_enabled" tfsdk:"click_tracking_enabled"`
	Feedback *bool   `json:"feedback_enabled" tfsdk:"feedback_enabled"`
	Archive  *bool   `json:"archive_enabled" tfsdk:"archive_enabled"`
}

// Keep credential material out of metadata, even when the API returns passwords.
func (c *client) smtpInventory(ctx context.Context, name, password string) (map[string]smtpInfo, bool, error) {
	var data struct {
		Results []struct {
			Username string `json:"username"`
			Password string `json:"email_password"`
			smtpInfo
		} `json:"results"`
		Error string `json:"error"`
		Code  string `json:"error_code"`
	}
	if err := c.request(ctx, "users/smtp/view", map[string]any{}, &data); err != nil {
		return nil, false, err
	}
	if data.Results == nil || data.Error != "" || data.Code != "" {
		return nil, false, errors.New("missing or invalid SMTP user inventory")
	}
	users := make(map[string]smtpInfo, len(data.Results))
	matched := false
	for _, row := range data.Results {
		if _, exists := users[row.Username]; exists || strings.TrimSpace(row.Username) == "" || row.Status == "" || row.Sending == nil || row.Limited == nil {
			return nil, false, errors.New("invalid or duplicate SMTP user metadata")
		}
		if row.Username == name && password != "" && row.Password == password {
			matched = true
		}
		users[row.Username] = row.smtpInfo
	}
	return users, matched, nil
}

func (u *smtpUsers) Read(ctx context.Context, _ datasource.ReadRequest, r *datasource.ReadResponse) {
	users, _, err := u.api.smtpInventory(ctx, "", "")
	if err != nil {
		r.Diagnostics.AddError("Cannot read SMTP users", err.Error())
		return
	}
	r.Diagnostics.Append(r.State.SetAttribute(ctx, path.Root("users"), users)...)
}
