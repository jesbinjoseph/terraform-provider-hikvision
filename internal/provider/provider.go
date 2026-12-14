// Package provider implements an OpenTofu/Terraform provider for Hikvision
// NVRs over ISAPI.
package provider

import (
	"context"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

var _ provider.Provider = (*hikProvider)(nil)

type hikProvider struct{ version string }

// New returns the provider factory used by main and by tests.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &hikProvider{version: version} }
}

type providerModel struct {
	Endpoint           types.String `tfsdk:"endpoint"`
	Username           types.String `tfsdk:"username"`
	Password           types.String `tfsdk:"password"`
	InsecureSkipVerify types.Bool   `tfsdk:"insecure_skip_verify"`
	TimeoutSeconds     types.Int64  `tfsdk:"timeout_seconds"`
}

func (p *hikProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "hikvision"
	resp.Version = p.version
}

func (p *hikProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the configuration of Hikvision NVRs over ISAPI (the HTTP/XML API of Hikvision devices).",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "Base URL of the device, e.g. http://192.168.1.64. Env: HIKVISION_ENDPOINT.",
			},
			"username": schema.StringAttribute{
				Optional:    true,
				Description: "Login user (default admin). Env: HIKVISION_USERNAME.",
			},
			"password": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Login password. Env: HIKVISION_PASSWORD. Hikvision locks the account after repeated failures, and the provider never retries a 401.",
			},
			"insecure_skip_verify": schema.BoolAttribute{
				Optional:    true,
				Description: "Skip TLS verification for https endpoints (devices ship self-signed certificates).",
			},
			"timeout_seconds": schema.Int64Attribute{
				Optional:    true,
				Description: "Per-request timeout (default 30).",
			},
		},
	}
}

func (p *hikProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	pick := func(v types.String, env, def string) string {
		if !v.IsNull() && !v.IsUnknown() {
			return v.ValueString()
		}
		if e := os.Getenv(env); e != "" {
			return e
		}
		return def
	}
	cfg := isapi.Config{
		Endpoint:  pick(m.Endpoint, "HIKVISION_ENDPOINT", ""),
		Username:  pick(m.Username, "HIKVISION_USERNAME", "admin"),
		Password:  pick(m.Password, "HIKVISION_PASSWORD", ""),
		Insecure:  m.InsecureSkipVerify.ValueBool(),
		UserAgent: "terraform-provider-hikvision/" + p.version,
	}
	if !m.TimeoutSeconds.IsNull() && !m.TimeoutSeconds.IsUnknown() {
		cfg.Timeout = time.Duration(m.TimeoutSeconds.ValueInt64()) * time.Second
	}
	if cfg.Endpoint == "" || cfg.Password == "" {
		resp.Diagnostics.AddError("Missing connection settings",
			"Set endpoint and password in the provider block or via HIKVISION_ENDPOINT / HIKVISION_PASSWORD.")
		return
	}
	c, err := isapi.New(cfg)
	if err != nil {
		resp.Diagnostics.AddError("Invalid provider configuration", err.Error())
		return
	}
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *hikProvider) Resources(_ context.Context) []func() resource.Resource {
	out := []func() resource.Resource{newSettingResource, newActivationResource}
	for _, s := range docSpecs() {
		out = append(out, func() resource.Resource { return &docResource{spec: s} })
	}
	return out
}

func (p *hikProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{newDeviceInfoDataSource}
}
