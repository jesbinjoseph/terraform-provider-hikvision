package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

type deviceInfoDataSource struct{ client *isapi.Client }

func newDeviceInfoDataSource() datasource.DataSource { return &deviceInfoDataSource{} }

var _ datasource.DataSourceWithConfigure = (*deviceInfoDataSource)(nil)

var deviceInfoFields = map[string]string{ // attribute -> element
	"device_name":      "deviceName",
	"device_type":      "deviceType",
	"model":            "model",
	"serial_number":    "serialNumber",
	"mac_address":      "macAddress",
	"firmware_version": "firmwareVersion",
	"firmware_build":   "firmwareReleasedDate",
}

func (d *deviceInfoDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_device_info"
}

func (d *deviceInfoDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*isapi.Client); ok {
		d.client = c
	}
}

func (d *deviceInfoDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := map[string]schema.Attribute{}
	for a, e := range deviceInfoFields {
		attrs[a] = schema.StringAttribute{Computed: true, Description: "ISAPI element " + e + "."}
	}
	resp.Schema = schema.Schema{Description: "Model, serial and firmware of the device (/ISAPI/System/deviceInfo).", Attributes: attrs}
}

func (d *deviceInfoDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	doc, err := d.client.Get(ctx, "/ISAPI/System/deviceInfo")
	if err != nil {
		resp.Diagnostics.AddError("Reading device info", err.Error())
		return
	}
	for a, e := range deviceInfoFields {
		v, _ := isapi.Text(doc.Root(), e)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(a), types.StringValue(v))...)
	}
}
