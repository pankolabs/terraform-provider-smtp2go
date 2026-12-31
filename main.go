package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	ps "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var version = "dev"

func main() {
	err := providerserver.Serve(context.Background(), func() provider.Provider { return smtpProvider{} }, providerserver.ServeOpts{Address: "registry.terraform.io/pankolabs/smtp2go"})
	if err != nil {
		log.Fatal(err)
	}
}

type smtpProvider struct{}

func (smtpProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName = "smtp2go"
	r.Version = version
}
func (smtpProvider) Schema(_ context.Context, _ provider.SchemaRequest, r *provider.SchemaResponse) {
	r.Schema.Attributes = map[string]ps.Attribute{"use_inventory_key": ps.BoolAttribute{Optional: true}}
}
func (smtpProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &smtpUsers{} },
		func() datasource.DataSource { return &webhooks{} },
		func() datasource.DataSource { return &accountInventory{} },
		func() datasource.DataSource { return &inventory{} }, func() datasource.DataSource { return &inventory{permissions: true} }}
}
func (smtpProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &apiKey{} },
		func() resource.Resource { return &keyLimit{} },
		func() resource.Resource { return &smtpUser{} },
		func() resource.Resource { return &webhook{} },
		func() resource.Resource { return &sender{} },
		func() resource.Resource { return &sender{verification: true} },
	}
}
func (smtpProvider) Configure(ctx context.Context, q provider.ConfigureRequest, r *provider.ConfigureResponse) {
	var inventory types.Bool
	r.Diagnostics.Append(q.Config.GetAttribute(ctx, path.Root("use_inventory_key"), &inventory)...)
	if r.Diagnostics.HasError() {
		return
	}
	if inventory.IsUnknown() {
		r.Diagnostics.AddError("Unknown credential selector", "Specify use_inventory_key before planning.")
		return
	}
	env := "SMTP2GO_API_KEY"
	if inventory.ValueBool() {
		env = "SMTP2GO_INVENTORY_KEY"
	}
	key := strings.TrimSpace(os.Getenv(env))
	if key == "" {
		r.Diagnostics.AddError("Missing credential", "Set "+env+".")
		return
	}
	r.ResourceData = &client{key: key, http: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	r.DataSourceData = r.ResourceData
}

type sender struct {
	verification bool
	api          *client
}

func (s *sender) Configure(_ context.Context, q resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if q.ProviderData != nil {
		s.api = q.ProviderData.(*client)
	}
}
func (s *sender) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_sender_domain"
	if s.verification {
		r.TypeName += "_verification"
	}
}
func (s *sender) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{"domain": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}}}
	if !s.verification {
		for _, key := range []string{"dkim_name", "dkim_value", "return_path_name", "return_path_value"} {
			attrs[key] = schema.StringAttribute{Computed: true}
		}
		attrs["verified"] = schema.BoolAttribute{Computed: true}
	}
	r.Schema = schema.Schema{Attributes: attrs}
}

var domainPath = path.Root("domain")
var valid = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func validName(name string) bool { return len(name) <= 253 && valid.MatchString(name) }
func (s *sender) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, r *resource.ValidateConfigResponse) {
	var name types.String
	r.Diagnostics.Append(q.Config.GetAttribute(ctx, domainPath, &name)...)
	if !name.IsUnknown() && !name.IsNull() && !validName(name.ValueString()) {
		r.Diagnostics.AddAttributeError(domainPath, "Invalid sender domain", "Use a lowercase DNS name such as example.com.")
	}
}
func (s *sender) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	if !validName(q.ID) {
		r.Diagnostics.AddError("Invalid import ID", "Use the lowercase sender domain.")
		return
	}
	resource.ImportStatePassthroughID(ctx, domainPath, q, r)
}

type state struct {
	Domain       string `tfsdk:"domain"`
	DKIM         string `tfsdk:"dkim_name"`
	DKIMTarget   string `tfsdk:"dkim_value"`
	Return       string `tfsdk:"return_path_name"`
	ReturnTarget string `tfsdk:"return_path_value"`
	Verified     bool   `tfsdk:"verified"`
}

func (d domain) state(name string) state {
	return state{name, d.DKIM + "._domainkey." + name, d.DKIMTarget, d.Return + "." + name, d.ReturnTarget, d.verified()}
}
func (s *sender) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var name string
	r.Diagnostics.Append(q.Plan.GetAttribute(ctx, domainPath, &name)...)
	if r.Diagnostics.HasError() {
		return
	}
	if s.verification {
		if err := s.api.verify(ctx, name); err != nil {
			r.Diagnostics.AddError("Verification failed", err.Error())
			return
		}
		r.Diagnostics.Append(r.State.SetAttribute(ctx, domainPath, name)...)
		return
	}
	if _, err := s.api.post(ctx, "add", name); err != nil {
		r.Diagnostics.AddError("Registration failed", err.Error())
		return
	}
	d, err := s.api.lookup(ctx, name)
	if err != nil || d == nil {
		r.Diagnostics.AddError("Cannot read registered domain", "Check registration and import the domain if it exists.")
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, d.state(name))...)
}
func (s *sender) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var name string
	r.Diagnostics.Append(q.State.GetAttribute(ctx, domainPath, &name)...)
	if r.Diagnostics.HasError() {
		return
	}
	d, err := s.api.lookup(ctx, name)
	if err != nil {
		r.Diagnostics.AddError("Cannot read sender domain", err.Error())
		return
	}
	if d == nil || (s.verification && !d.verified()) {
		r.State.RemoveResource(ctx)
		return
	}
	if !s.verification {
		r.Diagnostics.Append(r.State.Set(ctx, d.state(name))...)
	}
}
func (s *sender) Update(_ context.Context, _ resource.UpdateRequest, r *resource.UpdateResponse) {
	r.Diagnostics.AddError("Unexpected update", "Changing the domain requires replacement.")
}
func (s *sender) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	if s.verification {
		return
	}
	var name string
	r.Diagnostics.Append(q.State.GetAttribute(ctx, domainPath, &name)...)
	if r.Diagnostics.HasError() {
		return
	}
	if _, err := s.api.post(ctx, "remove", name); err != nil {
		r.Diagnostics.AddError("Cannot remove sender domain", err.Error())
	}
}
