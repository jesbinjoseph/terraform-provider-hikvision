package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

// activationResource activates a factory-state device with the provider's
// password. On an activated device it only checks that the login works.
//
// Read removes it from state while the device is unactivated, so after a
// factory reset the plan shows it (and everything that depends on it) as
// "create", and apply activates first.
type activationResource struct{ client *isapi.Client }

var (
	_ resource.ResourceWithConfigure   = (*activationResource)(nil)
	_ resource.ResourceWithImportState = (*activationResource)(nil)
)

func newActivationResource() resource.Resource { return &activationResource{} }

func (r *activationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_activation"
}

func (r *activationResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*isapi.Client); ok {
		r.client = c
	}
}

func (r *activationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Activates the device (sets the admin password) with the provider's password if it is in " +
			"factory state, then verifies the login. Make every other resource depend on it. " +
			"Destroying it only removes it from state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		},
	}
}

func (r *activationResource) ensure(ctx context.Context, resp *resource.CreateResponse) {
	activated, err := r.client.ActivationStatus(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading activation status", err.Error())
		return
	}
	if !activated {
		if err := r.client.Activate(ctx); err != nil {
			resp.Diagnostics.AddError("Activating the device", err.Error())
			return
		}
	}
	// Prove the password works (after activation: that it was set as intended).
	if _, err := r.client.Get(ctx, "/ISAPI/System/deviceInfo"); err != nil {
		msg := err.Error()
		if !activated {
			msg = "The device accepted the activation but the login now fails, so the password it stored " +
				"differs from the provider's. Factory-reset the device and activate it by hand. " + msg
		}
		resp.Diagnostics.AddError("Verifying the login", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), "activation")...)
}

func (r *activationResource) Create(ctx context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	r.ensure(ctx, resp)
}

func (r *activationResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	activated, err := r.client.ActivationStatus(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Reading activation status", err.Error())
		return
	}
	if !activated {
		resp.State.RemoveResource(ctx)
	}
}

func (r *activationResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}

func (r *activationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *activationResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), "activation")...)
}
