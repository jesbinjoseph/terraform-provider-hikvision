package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

// settingResource is the escape hatch: any ISAPI document, any elements.
//
//	resource "hikvision_isapi_setting" "ssh" {
//	  path   = "/ISAPI/System/Network/ssh"
//	  values = { "enabled" = "false" }
//	}
type settingResource struct{ client *isapi.Client }

var (
	_ resource.ResourceWithConfigure   = (*settingResource)(nil)
	_ resource.ResourceWithImportState = (*settingResource)(nil)
)

func newSettingResource() resource.Resource { return &settingResource{} }

type settingModel struct {
	ID     types.String `tfsdk:"id"`
	Path   types.String `tfsdk:"path"`
	Values types.Map    `tfsdk:"values"`
}

func (r *settingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_isapi_setting"
}

func (r *settingResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*isapi.Client); ok {
		r.client = c
	}
}

func (r *settingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Sets element values in any ISAPI document (GET, change the listed elements, PUT). " +
			"Use it for settings without a typed resource. Destroying it only removes it from state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"path": schema.StringAttribute{Required: true,
				Description:   "Document URL path, e.g. /ISAPI/System/Network/ssh.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"values": schema.MapAttribute{Required: true, ElementType: types.StringType,
				Description: "Element path (relative to the root element, slash-separated) to text value."},
		},
	}
}

func (r *settingResource) values(ctx context.Context, m settingModel) (map[string]string, error) {
	out := map[string]string{}
	if d := m.Values.ElementsAs(ctx, &out, false); d.HasError() {
		return nil, fmt.Errorf("reading values")
	}
	return out, nil
}

func (r *settingResource) write(ctx context.Context, m settingModel) error {
	p := m.Path.ValueString()
	vals, err := r.values(ctx, m)
	if err != nil {
		return err
	}
	doc, err := r.client.Get(ctx, p)
	if err != nil {
		return err
	}
	before, _ := doc.WriteToString()
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		isapi.SetText(doc.Root(), k, vals[k])
	}
	if after, _ := doc.WriteToString(); after == before {
		return nil
	}
	_, err = r.client.Put(ctx, p, doc)
	return err
}

// read refreshes the configured keys from the device.
func (r *settingResource) read(ctx context.Context, m *settingModel) error {
	vals, err := r.values(ctx, *m)
	if err != nil {
		return err
	}
	doc, err := r.client.Get(ctx, m.Path.ValueString())
	if err != nil {
		return err
	}
	cur := map[string]string{}
	for k := range vals {
		v, _ := isapi.Text(doc.Root(), k) // absent reads as "", so the plan shows it
		cur[k] = v
	}
	mv, d := types.MapValueFrom(ctx, types.StringType, cur)
	if d.HasError() {
		return fmt.Errorf("building values")
	}
	m.Values = mv
	return nil
}

func (r *settingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m settingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, m); err != nil {
		resp.Diagnostics.AddError("Writing "+m.Path.ValueString(), err.Error())
		return
	}
	m.ID = m.Path
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *settingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m settingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.read(ctx, &m); err != nil {
		if isapi.IsNotActivated(err) {
			resp.State.RemoveResource(ctx) // factory state: recreate after activation
			return
		}
		resp.Diagnostics.AddError("Reading "+m.Path.ValueString(), err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *settingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m settingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, m); err != nil {
		resp.Diagnostics.AddError("Writing "+m.Path.ValueString(), err.Error())
		return
	}
	m.ID = m.Path
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *settingResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
	// State only: the device keeps the values.
}

// ImportState takes "<path>" or "<path>#<elem>,<elem>" to also record which
// elements are managed (so the first plan shows real differences).
func (r *settingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	p, elems, _ := strings.Cut(req.ID, "#")
	vals := map[string]string{}
	for _, e := range strings.Split(elems, ",") {
		if e = strings.TrimSpace(e); e != "" {
			vals[e] = ""
		}
	}
	mv, d := types.MapValueFrom(ctx, types.StringType, vals)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), p)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), p)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("values"), mv)...)
}
