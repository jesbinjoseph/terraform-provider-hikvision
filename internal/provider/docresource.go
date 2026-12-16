package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/beevik/etree"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

// A docResource manages selected elements of one ISAPI XML document.
//
// Writes are read-modify-write: GET the document, change only the elements that are set in the configuration, PUT it back. Elements the provider does not model survive untouched, which is what keeps this workable across firmware versions.
//
// Attribute semantics:
//   - Set in config: managed. Drift on the device shows up in the plan.
//   - Not set: unmanaged. The device's value is recorded in state, but never
//     written and never shown as a diff.
//   - writeOnly (passwords): the device never returns them, so drift cannot be
//     detected; they are sent on every create/update of the resource.
//   - readOnly: reported by the device, never written.

type kind int

const (
	kString kind = iota
	kInt
	kBool
	kStringSet
	kIntList
)

type field struct {
	name, desc string
	path       string // element path relative to the document root
	kind       kind
	all        bool     // the path matches repeated elements; write all, read must agree
	enum       []string // allowed values (strings only)
	sensitive  bool
	writeOnly  bool
	readOnly   bool
	// Custom codecs for values that are not a single element's text. Values are string, int64, bool, []string or []int64 by kind.
	get func(root *etree.Element) (any, bool, error)
	set func(root *etree.Element, v any) error
}

// collSpec marks a document as an object that can be created and deleted (e.g. a camera channel). Without it the document always exists and the resource only adjusts it.
type collSpec struct {
	listURL  string                  // GET returns all objects
	itemTag  string                  // element name of one object in the list
	template func(key string) string // skeleton for a new object
}

type docSpec struct {
	typeName string
	desc     string
	keyName  string // "" for a singleton document
	keyDesc  string
	keyKind  kind // kInt or kString
	url      func(key string) string
	coll     *collSpec
	fields   []field
}

type docResource struct {
	spec   docSpec
	client *isapi.Client
}

var (
	_ resource.ResourceWithConfigure   = (*docResource)(nil)
	_ resource.ResourceWithImportState = (*docResource)(nil)
)

func (r *docResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.spec.typeName
}

func (r *docResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*isapi.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *docResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Computed:      true,
			Description:   "The key for keyed resources, otherwise the resource type name.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
	if r.spec.keyName != "" {
		if r.spec.keyKind == kInt {
			attrs[r.spec.keyName] = schema.Int64Attribute{Required: true, Description: r.spec.keyDesc,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}}
		} else {
			attrs[r.spec.keyName] = schema.StringAttribute{Required: true, Description: r.spec.keyDesc,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}}
		}
	}
	for _, f := range r.spec.fields {
		attrs[f.name] = f.schemaAttr()
	}
	desc := r.spec.desc
	if r.spec.coll == nil {
		desc += " Destroying this resource only removes it from state; the device keeps its settings."
	}
	resp.Schema = schema.Schema{Description: desc, Attributes: attrs}
}

func (f field) schemaAttr() schema.Attribute {
	optional := !f.readOnly
	computed := !f.writeOnly
	desc := f.desc
	if f.path != "" {
		desc += fmt.Sprintf(" (ISAPI element %q)", f.path)
	}
	switch f.kind {
	case kInt:
		a := schema.Int64Attribute{Optional: optional, Computed: computed, Sensitive: f.sensitive, Description: desc}
		if computed {
			a.PlanModifiers = []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
		}
		return a
	case kBool:
		a := schema.BoolAttribute{Optional: optional, Computed: computed, Sensitive: f.sensitive, Description: desc}
		if computed {
			a.PlanModifiers = []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}
		}
		return a
	case kStringSet:
		a := schema.SetAttribute{ElementType: types.StringType, Optional: optional, Computed: computed, Sensitive: f.sensitive, Description: desc}
		if computed {
			a.PlanModifiers = []planmodifier.Set{setplanmodifier.UseStateForUnknown()}
		}
		return a
	case kIntList:
		a := schema.ListAttribute{ElementType: types.Int64Type, Optional: optional, Computed: computed, Sensitive: f.sensitive, Description: desc}
		if computed {
			a.PlanModifiers = []planmodifier.List{listplanmodifier.UseStateForUnknown()}
		}
		return a
	default:
		a := schema.StringAttribute{Optional: optional, Computed: computed, Sensitive: f.sensitive, Description: desc}
		if computed {
			a.PlanModifiers = []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
		}
		if len(f.enum) > 0 {
			a.Validators = []validator.String{stringvalidator.OneOf(f.enum...)}
		}
		return a
	}
}

// read extracts the field's value from a document. ok=false: element absent.
func (f field) read(root *etree.Element) (any, bool, error) {
	if f.get != nil {
		return f.get(root)
	}
	var s string
	var ok bool
	if f.all {
		s, ok = isapi.TextAll(root, f.path)
	} else {
		s, ok = isapi.Text(root, f.path)
	}
	if !ok {
		return nil, false, nil
	}
	switch f.kind {
	case kInt:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, false, fmt.Errorf("element %q: %q is not a number (values differ across blocks?)", f.path, s)
		}
		return n, true, nil
	case kBool:
		if s != "true" && s != "false" {
			return nil, false, fmt.Errorf("element %q: %q is not a boolean (values differ across blocks?)", f.path, s)
		}
		return s == "true", true, nil
	default:
		return s, true, nil
	}
}

func (f field) write(root *etree.Element, v any) error {
	if f.set != nil {
		return f.set(root, v)
	}
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case int64:
		s = strconv.FormatInt(x, 10)
	case bool:
		s = strconv.FormatBool(x)
	default:
		return fmt.Errorf("field %s: no default codec for %T", f.name, v)
	}
	if f.all {
		return isapi.SetTextAll(root, f.path, s)
	}
	isapi.SetText(root, f.path, s)
	return nil
}

type attrGetter interface {
	GetAttribute(context.Context, path.Path, interface{}) diag.Diagnostics
}

// planValue returns the configured value of a field; ok=false if null/unknown.
func planValue(ctx context.Context, g attrGetter, f field) (any, bool, diag.Diagnostics) {
	p := path.Root(f.name)
	var diags diag.Diagnostics
	switch f.kind {
	case kInt:
		var v types.Int64
		diags = g.GetAttribute(ctx, p, &v)
		if v.IsNull() || v.IsUnknown() {
			return nil, false, diags
		}
		return v.ValueInt64(), true, diags
	case kBool:
		var v types.Bool
		diags = g.GetAttribute(ctx, p, &v)
		if v.IsNull() || v.IsUnknown() {
			return nil, false, diags
		}
		return v.ValueBool(), true, diags
	case kStringSet:
		var v types.Set
		diags = g.GetAttribute(ctx, p, &v)
		if v.IsNull() || v.IsUnknown() {
			return nil, false, diags
		}
		out := []string{}
		diags.Append(v.ElementsAs(ctx, &out, false)...)
		return out, true, diags
	case kIntList:
		var v types.List
		diags = g.GetAttribute(ctx, p, &v)
		if v.IsNull() || v.IsUnknown() {
			return nil, false, diags
		}
		out := []int64{}
		diags.Append(v.ElementsAs(ctx, &out, false)...)
		return out, true, diags
	default:
		var v types.String
		diags = g.GetAttribute(ctx, p, &v)
		if v.IsNull() || v.IsUnknown() {
			return nil, false, diags
		}
		return v.ValueString(), true, diags
	}
}

func stateValue(ctx context.Context, f field, v any, present bool) (attr.Value, diag.Diagnostics) {
	switch f.kind {
	case kInt:
		if !present {
			return types.Int64Null(), nil
		}
		return types.Int64Value(v.(int64)), nil
	case kBool:
		if !present {
			return types.BoolNull(), nil
		}
		return types.BoolValue(v.(bool)), nil
	case kStringSet:
		if !present {
			return types.SetNull(types.StringType), nil
		}
		return types.SetValueFrom(ctx, types.StringType, v.([]string))
	case kIntList:
		if !present {
			return types.ListNull(types.Int64Type), nil
		}
		return types.ListValueFrom(ctx, types.Int64Type, v.([]int64))
	default:
		if !present {
			return types.StringNull(), nil
		}
		return types.StringValue(v.(string)), nil
	}
}

func (r *docResource) keyFrom(ctx context.Context, g attrGetter) (string, diag.Diagnostics) {
	if r.spec.keyName == "" {
		return "", nil
	}
	if r.spec.keyKind == kInt {
		var v types.Int64
		d := g.GetAttribute(ctx, path.Root(r.spec.keyName), &v)
		return strconv.FormatInt(v.ValueInt64(), 10), d
	}
	var v types.String
	d := g.GetAttribute(ctx, path.Root(r.spec.keyName), &v)
	return v.ValueString(), d
}

func (r *docResource) idFor(key string) string {
	if key == "" {
		return r.spec.typeName
	}
	return key
}

// fetch returns the object's element; exists=false if a collection object or a channel is absent.
func (r *docResource) fetch(ctx context.Context, key string) (*etree.Element, bool, error) {
	if c := r.spec.coll; c != nil {
		doc, err := r.client.Get(ctx, c.listURL)
		if err != nil {
			return nil, false, err
		}
		for _, it := range doc.Root().ChildElements() {
			if it.Tag != c.itemTag {
				continue
			}
			if id, _ := isapi.Text(it, "id"); id == key {
				return it, true, nil
			}
		}
		return nil, false, nil
	}
	doc, err := r.client.Get(ctx, r.spec.url(key))
	if r.spec.keyName != "" && isapi.IsInvalidOperation(err) {
		return nil, false, nil // the channel is gone, e.g. after "restore defaults"
	}
	if err != nil {
		return nil, false, err
	}
	return doc.Root(), true, nil
}

// refresh writes the device's values into st. exists=false: object gone.
func (r *docResource) refresh(ctx context.Context, key string, st *tfsdk.State) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	root, exists, err := r.fetch(ctx, key)
	if isapi.IsNotActivated(err) {
		// Factory state: nothing is configured. Treat as gone, so the plan shows a create that runs after hikvision_activation.
		return false, diags
	}
	if err != nil {
		diags.AddError("Reading "+r.spec.typeName, err.Error())
		return false, diags
	}
	if !exists {
		return false, diags
	}
	for _, f := range r.spec.fields {
		if f.writeOnly {
			continue // keep what state already has
		}
		v, present, err := f.read(root)
		if err != nil {
			diags.AddError("Reading "+r.spec.typeName+"."+f.name, err.Error())
			continue
		}
		sv, d := stateValue(ctx, f, v, present)
		diags.Append(d...)
		diags.Append(st.SetAttribute(ctx, path.Root(f.name), sv)...)
	}
	return true, diags
}

// applyPlan writes every configured field into root.
func (r *docResource) applyPlan(ctx context.Context, plan attrGetter, root *etree.Element) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, f := range r.spec.fields {
		if f.readOnly {
			continue
		}
		v, ok, d := planValue(ctx, plan, f)
		diags.Append(d...)
		if !ok {
			continue
		}
		if err := f.write(root, v); err != nil {
			diags.AddError("Setting "+r.spec.typeName+"."+f.name, err.Error())
		}
	}
	return diags
}

// putIfChanged applies the plan to a fetched document and PUTs it only if something changed, so a no-op apply does not make the NVR reconnect cameras.
func (r *docResource) putIfChanged(ctx context.Context, key string, plan attrGetter, diags *diag.Diagnostics) {
	doc, err := r.client.Get(ctx, r.spec.url(key))
	if err != nil {
		diags.AddError("Reading "+r.spec.typeName, err.Error())
		return
	}
	before, _ := doc.WriteToString()
	diags.Append(r.applyPlan(ctx, plan, doc.Root())...)
	if diags.HasError() {
		return
	}
	after, _ := doc.WriteToString()
	if before == after && !r.hasWriteOnly(ctx, plan) {
		tflog.Info(ctx, "document already matches, skipping PUT", map[string]any{"url": r.spec.url(key)})
		return
	}
	res, err := r.client.Put(ctx, r.spec.url(key), doc)
	if err != nil {
		diags.AddError("Writing "+r.spec.typeName, err.Error())
		return
	}
	warnReboot(diags, res, r.spec.typeName)
}

// hasWriteOnly reports whether the plan sets a write-only field, which the before/after comparison cannot see (the GET never contains it).
func (r *docResource) hasWriteOnly(ctx context.Context, plan attrGetter) bool {
	for _, f := range r.spec.fields {
		if f.writeOnly {
			if _, ok, _ := planValue(ctx, plan, f); ok {
				return true
			}
		}
	}
	return false
}

func (r *docResource) create(ctx context.Context, key string, plan attrGetter, diags *diag.Diagnostics) {
	c := r.spec.coll
	if c == nil {
		r.putIfChanged(ctx, key, plan, diags)
		return
	}
	_, exists, err := r.fetch(ctx, key)
	if err != nil {
		diags.AddError("Reading "+r.spec.typeName, err.Error())
		return
	}
	if exists { // adopt an object that is already there
		r.putIfChanged(ctx, key, plan, diags)
		return
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromString(c.template(key)); err != nil {
		diags.AddError("Internal error: bad template", err.Error())
		return
	}
	diags.Append(r.applyPlan(ctx, plan, doc.Root())...)
	if diags.HasError() {
		return
	}
	// Some firmwares create with PUT on the object's URL. Others (including the DS-7608NI-K1 on V4.72) refuse that and only accept POST on the list, which ignores the requested id and takes the lowest free slot.
	res, putErr := r.client.Put(ctx, r.spec.url(key), doc)
	if putErr == nil {
		warnReboot(diags, res, r.spec.typeName)
		r.waitApplied(ctx, key, plan)
		return
	}
	adopted := r.postIntoSlot(ctx, key, doc, putErr, diags)
	if diags.HasError() {
		return
	}
	if adopted {
		r.putIfChanged(ctx, key, plan, diags)
	}
	r.waitApplied(ctx, key, plan)
}

// collCreateMu serialises object creation across all resources of the provider, so POSTs (which take the lowest free slot) cannot race.
var collCreateMu sync.Mutex

// postIntoSlot creates the object with POST once the device's lowest free slot is the wanted one. While a lower slot is free it waits: another resource in the same apply is usually about to fill it. Returns adopted=true if the slot got filled meanwhile (then the caller updates it instead).
func (r *docResource) postIntoSlot(ctx context.Context, key string, doc *etree.Document,
	putErr error, diags *diag.Diagnostics) (adopted bool) {
	want, err := strconv.Atoi(key)
	if err != nil {
		diags.AddError("Creating "+r.spec.typeName, fmt.Sprintf("PUT failed (%v) and POST needs a numeric key, got %q", putErr, key))
		return false
	}
	deadline := time.Now().Add(slotWait)
	for {
		collCreateMu.Lock()
		free, err := r.lowestFreeSlot(ctx)
		if err != nil {
			collCreateMu.Unlock()
			diags.AddError("Reading "+r.spec.typeName, err.Error())
			return false
		}
		switch {
		case free == want:
			res, postErr := r.client.Post(ctx, r.spec.coll.listURL, doc)
			collCreateMu.Unlock()
			if postErr != nil {
				diags.AddError("Creating "+r.spec.typeName, fmt.Sprintf("PUT failed: %v\nPOST failed: %v", putErr, postErr))
				return false
			}
			if res.ID != "" && res.ID != key {
				diags.AddError("Created at the wrong slot",
					fmt.Sprintf("the device created %s %s instead of %s; delete it on the device and apply again", r.spec.typeName, res.ID, key))
				return false
			}
			warnReboot(diags, res, r.spec.typeName)
			return false
		case free > want: // our slot got filled while we waited
			collCreateMu.Unlock()
			return true
		}
		collCreateMu.Unlock()
		if time.Now().After(deadline) {
			diags.AddError("Cannot create "+r.spec.typeName+" "+key,
				fmt.Sprintf("this device only creates into its lowest free slot, and slot %d is still free. "+
					"Number the channels without gaps (1, 2, 3, ...), or add channel %d too.", free, free))
			return false
		}
		select {
		case <-ctx.Done():
			diags.AddError("Creating "+r.spec.typeName, ctx.Err().Error())
			return false
		case <-time.After(slotPoll):
		}
	}
}

// Tunable for tests.
var (
	slotWait  = 90 * time.Second
	slotPoll  = 2 * time.Second
	applyWait = 15 * time.Second
)

func (r *docResource) lowestFreeSlot(ctx context.Context) (int, error) {
	doc, err := r.client.Get(ctx, r.spec.coll.listURL)
	if err != nil {
		return 0, err
	}
	used := map[int]bool{}
	for _, it := range doc.Root().ChildElements() {
		if it.Tag != r.spec.coll.itemTag {
			continue
		}
		if s, ok := isapi.Text(it, "id"); ok {
			if n, err := strconv.Atoi(s); err == nil {
				used[n] = true
			}
		}
	}
	n := 1
	for used[n] {
		n++
	}
	return n, nil
}

// waitApplied polls until the device reports the configured values: this NVR applies a new camera's name a moment after acknowledging the create, and reading too early makes OpenTofu report an inconsistent result.
func (r *docResource) waitApplied(ctx context.Context, key string, plan attrGetter) {
	deadline := time.Now().Add(applyWait)
	for {
		root, exists, err := r.fetch(ctx, key)
		if err == nil && exists && r.matches(ctx, root, plan) {
			return
		}
		if time.Now().After(deadline) {
			return // let refresh report what the device has
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(slotPoll / 2):
		}
	}
}

func (r *docResource) matches(ctx context.Context, root *etree.Element, plan attrGetter) bool {
	for _, f := range r.spec.fields {
		if f.writeOnly || f.readOnly || f.get != nil {
			continue
		}
		want, ok, _ := planValue(ctx, plan, f)
		if !ok {
			continue
		}
		got, present, err := f.read(root)
		if err != nil || !present || got != want {
			return false
		}
	}
	return true
}

func warnReboot(diags *diag.Diagnostics, res isapi.Result, what string) {
	if res.RebootRequired {
		diags.AddWarning("Reboot required", "The device says the change to "+what+" takes effect after a reboot.")
	}
}

func (r *docResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	key, d := r.keyFrom(ctx, req.Plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.create(ctx, key, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.State.Raw = req.Plan.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), r.idFor(key))...)
	exists, d := r.refresh(ctx, key, &resp.State)
	resp.Diagnostics.Append(d...)
	if !exists && !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddError("Created object not found", r.spec.typeName+" "+key+" is not on the device after creation.")
	}
}

func (r *docResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	key, d := r.keyFrom(ctx, req.State)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	exists, d := r.refresh(ctx, key, &resp.State)
	resp.Diagnostics.Append(d...)
	if !exists && !resp.Diagnostics.HasError() {
		resp.State.RemoveResource(ctx) // e.g. a channel that vanished in a factory reset
	}
}

func (r *docResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	key, d := r.keyFrom(ctx, req.Plan)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.putIfChanged(ctx, key, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.spec.coll != nil {
		r.waitApplied(ctx, key, req.Plan)
	}
	resp.State.Raw = req.Plan.Raw
	_, d = r.refresh(ctx, key, &resp.State)
	resp.Diagnostics.Append(d...)
}

func (r *docResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.spec.coll == nil {
		tflog.Info(ctx, "removing from state only; the device keeps its settings", map[string]any{"type": r.spec.typeName})
		return
	}
	key, d := r.keyFrom(ctx, req.State)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.Delete(ctx, r.spec.url(key)); err != nil {
		if _, exists, ferr := r.fetch(ctx, key); ferr == nil && !exists {
			return // already gone
		}
		resp.Diagnostics.AddError("Deleting "+r.spec.typeName, err.Error())
	}
}

// ImportState takes the key (e.g. a channel number) or, for singletons, any string such as the type name.
func (r *docResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	key := strings.TrimSpace(req.ID)
	switch {
	case r.spec.keyName == "":
		key = ""
	case r.spec.keyKind == kInt:
		n, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("%s: want a number, got %q", r.spec.keyName, req.ID))
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(r.spec.keyName), n)...)
	default:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(r.spec.keyName), key)...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), r.idFor(key))...)
}
