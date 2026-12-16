package provider

// Lifecycle tests against an in-memory fake NVR, driven by the real OpenTofu/Terraform binary through terraform-plugin-testing. Run with `make -C nvr test` (it sets TF_ACC_TERRAFORM_PATH to tofu).

import (
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/isapi"
)

var seed = map[string]string{
	"/ISAPI/System/deviceInfo": `<?xml version="1.0" encoding="UTF-8" ?>
<DeviceInfo version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema"><deviceName>Network Video Recorder</deviceName><model>DS-FAKE-NVR</model></DeviceInfo>`,
	"/ISAPI/System/time": `<?xml version="1.0" encoding="UTF-8" ?>
<Time version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema"><timeMode>manual</timeMode><localTime>2026-01-01T00:00:00+08:00</localTime><timeZone>CST-8:00:00</timeZone></Time>`,
	"/ISAPI/System/Network/ssh": `<?xml version="1.0" encoding="UTF-8" ?>
<SSH version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema"><enabled>true</enabled></SSH>`,
	"/ISAPI/Event/triggers/VMD-1": `<?xml version="1.0" encoding="UTF-8" ?>
<EventTrigger version="2.0" xmlns="http://www.isapi.org/ver20/XMLSchema"><id>VMD-1</id><eventType>VMD</eventType><dynVideoInputChannelID>1</dynVideoInputChannelID>
<EventTriggerNotificationList version="2.0" xmlns="http://www.isapi.org/ver20/XMLSchema"></EventTriggerNotificationList></EventTrigger>`,
	"/ISAPI/ContentMgmt/record/tracks/101": `<?xml version="1.0" encoding="UTF-8" ?>
<Track version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema"><id>101</id><Channel>101</Channel><Enable>false</Enable>
<TrackSchedule><ScheduleBlockList><ScheduleBlock>` + strings.Repeat(`<ScheduleAction><Actions><Record>true</Record><ActionRecordingMode>MOTION</ActionRecordingMode></Actions></ScheduleAction>`, 7) + `</ScheduleBlock></ScheduleBlockList></TrackSchedule>
<CustomExtensionList><CustomExtension><enableSchedule>false</enableSchedule><SaveAudio>false</SaveAudio><PreRecordTimeSeconds>5</PreRecordTimeSeconds><PostRecordTimeSeconds opt="30,60">30</PostRecordTimeSeconds></CustomExtension></CustomExtensionList></Track>`,
}

const camList = "/ISAPI/ContentMgmt/InputProxy/channels"

// fakeNVR stores documents and camera channels. Like the real device it never returns camera passwords.
type fakeNVR struct {
	mu              sync.Mutex
	docs            map[string]string
	cams            map[string]*etree.Document
	passwords       map[string]string
	rejectPutCreate bool // behave like firmware that only creates channels via POST
	puts            int

	// Activation (unauthenticated handshake). While !activated, every other request gets 403, like the real device.
	activated   bool
	adminPass   string // password set by activation
	challengeHx string // random key handed out by the last challenge (hex)

	// pendingNames models the real NVR applying a POSTed camera's name a moment after the create: until then GET shows "IPCamera 0N".
	pendingNames map[string]pendingName
}

func newFakeNVR() *fakeNVR {
	f := &fakeNVR{activated: true}
	f.factoryReset()
	return f
}

type pendingName struct {
	name string
	at   time.Time
}

// fullReset is a factory default: configuration and activation are gone.
func (f *fakeNVR) fullReset() {
	f.factoryReset()
	f.mu.Lock()
	f.activated, f.adminPass = false, ""
	f.mu.Unlock()
}

// serveActivation implements the device side of the handshake, written from the protocol description independently of the client code.
func (f *fakeNVR) serveActivation(w http.ResponseWriter, r *http.Request, body []byte) bool {
	text := func(tag string) string {
		d := etree.NewDocument()
		if d.ReadFromBytes(body) != nil || d.Root() == nil {
			return ""
		}
		if e := d.Root().FindElement("//" + tag); e != nil {
			return e.Text()
		}
		return ""
	}
	switch r.URL.Path {
	case "/SDK/activateStatus":
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8" ?><ActivateStatus><Activated>%t</Activated></ActivateStatus>`, f.activated)
	case "/ISAPI/Security/challenge":
		hexMod, _ := base64.StdEncoding.DecodeString(text("key"))
		n, ok := new(big.Int).SetString(string(hexMod), 16)
		if !ok {
			http.Error(w, "bad public key", http.StatusBadRequest)
			return true
		}
		rnd := make([]byte, 16)
		_, _ = rand.Read(rnd)
		f.challengeHx = hex.EncodeToString(rnd)
		ct, err := rsa.EncryptPKCS1v15(rand.Reader, &rsa.PublicKey{N: n, E: 65537}, []byte(f.challengeHx))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return true
		}
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8" ?><Challenge><key>%s</key></Challenge>`,
			base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(ct))))
	case "/ISAPI/System/activate":
		hx, _ := base64.StdEncoding.DecodeString(text("password"))
		ct, err := hex.DecodeString(string(hx))
		key, _ := hex.DecodeString(f.challengeHx)
		blk, kerr := aes.NewCipher(key)
		if err != nil || kerr != nil || len(ct) == 0 || len(ct)%16 != 0 {
			http.Error(w, "bad password encoding", http.StatusBadRequest)
			return true
		}
		pt := make([]byte, len(ct))
		for i := 0; i < len(ct); i += 16 {
			blk.Decrypt(pt[i:i+16], ct[i:i+16])
		}
		if string(pt[:16]) != f.challengeHx[:16] {
			http.Error(w, "challenge prefix mismatch", http.StatusBadRequest)
			return true
		}
		f.adminPass = strings.TrimRight(string(pt[16:]), "\x00")
		f.activated = true
		ok(w, "")
	default:
		if !f.activated {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `<ResponseStatus><statusCode>4</statusCode><statusString>Invalid Operation</statusString><subStatusCode>notActivated</subStatusCode></ResponseStatus>`)
			return true
		}
		return false
	}
	return true
}

func (f *fakeNVR) factoryReset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docs = map[string]string{}
	for k, v := range seed {
		f.docs[k] = v
	}
	f.cams = map[string]*etree.Document{}
	f.passwords = map[string]string{}
	f.pendingNames = map[string]pendingName{}
}

func (f *fakeNVR) set(path, elem, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := etree.NewDocument()
	_ = d.ReadFromString(f.docs[path])
	d.Root().SelectElement(elem).SetText(value)
	f.docs[path], _ = d.WriteToString()
}

func ok(w http.ResponseWriter, id string) {
	idx := ""
	if id != "" {
		idx = "<id>" + id + "</id>"
	}
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8" ?><ResponseStatus><statusCode>1</statusCode><statusString>OK</statusString>%s</ResponseStatus>`, idx)
}

func notFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprint(w, `<ResponseStatus><statusCode>4</statusCode><statusString>Invalid Operation</statusString><subStatusCode>notSupport</subStatusCode></ResponseStatus>`)
}

var chanDoc = regexp.MustCompile(`^/ISAPI/(?:(?:Streaming/channels|ContentMgmt/record/tracks)/(\d+)\d\d|Event/triggers/(?:VMD|videoloss)-(\d+))$`)

func (f *fakeNVR) storeCam(id string, body []byte) error {
	d := etree.NewDocument()
	if err := d.ReadFromBytes(body); err != nil {
		return err
	}
	src := d.Root().SelectElement("sourceInputPortDescriptor")
	if pw := src.SelectElement("password"); pw != nil {
		f.passwords[id] = pw.Text()
		src.RemoveChild(pw)
	}
	src.CreateElement("model").SetText("DS-FAKE")
	f.cams[id] = d
	return nil
}

func (f *fakeNVR) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	for id, pn := range f.pendingNames {
		if time.Now().After(pn.at) && f.cams[id] != nil {
			f.cams[id].Root().SelectElement("name").SetText(pn.name)
			delete(f.pendingNames, id)
		}
	}
	if f.serveActivation(w, r, body) {
		return
	}
	p := r.URL.Path
	switch {
	case p == camList && r.Method == http.MethodGet:
		ids := make([]string, 0, len(f.cams))
		for id := range f.cams {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8" ?><InputProxyChannelList version="1.0" xmlns="http://www.hikvision.com/ver20/XMLSchema">`)
		for _, id := range ids {
			d := etree.NewDocument()
			d.SetRoot(f.cams[id].Root().Copy())
			x, _ := d.WriteToString()
			b.WriteString(x)
		}
		b.WriteString(`</InputProxyChannelList>`)
		fmt.Fprint(w, b.String())
	case p == camList && r.Method == http.MethodPost:
		// Like the DS-7608NI-K1: the requested id is ignored, the camera goes into the lowest free slot, and the name appears a moment later.
		n := 1
		for f.cams[strconv.Itoa(n)] != nil {
			n++
		}
		id := strconv.Itoa(n)
		d := etree.NewDocument()
		_ = d.ReadFromBytes(body)
		d.Root().SelectElement("id").SetText(id)
		name := d.Root().SelectElement("name")
		f.pendingNames[id] = pendingName{name: name.Text(), at: time.Now().Add(300 * time.Millisecond)}
		name.SetText("IPCamera 0" + id)
		b, _ := d.WriteToBytes()
		if err := f.storeCam(id, b); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ok(w, id)
	case strings.HasPrefix(p, camList+"/"):
		id := strings.TrimPrefix(p, camList+"/")
		cam, exists := f.cams[id]
		switch r.Method {
		case http.MethodGet:
			if !exists {
				notFound(w)
				return
			}
			s, _ := cam.WriteToString()
			fmt.Fprint(w, s)
		case http.MethodPut:
			if !exists && f.rejectPutCreate {
				notFound(w)
				return
			}
			f.puts++
			if err := f.storeCam(id, body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			ok(w, "")
		case http.MethodDelete:
			delete(f.cams, id)
			ok(w, "")
		}
	default:
		// Like the DS-7608NI-K1: while a channel has no camera, its streams answer 403 notSupport and its tracks and triggers 403 invalidOperation.
		if m := chanDoc.FindStringSubmatch(p); m != nil && f.cams[m[1]+m[2]] == nil {
			sub := "invalidOperation"
			if strings.HasPrefix(p, "/ISAPI/Streaming/") {
				sub = "notSupport"
			}
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprintf(w, `<ResponseStatus><statusCode>4</statusCode><statusString>Invalid Operation</statusString><subStatusCode>%s</subStatusCode></ResponseStatus>`, sub)
			return
		}
		doc, exists := f.docs[p]
		if !exists {
			notFound(w)
			return
		}
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, doc)
		case http.MethodPut:
			f.puts++
			f.docs[p] = string(body)
			ok(w, "")
		default:
			notFound(w)
		}
	}
}

func factories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"hikvision": providerserver.NewProtocol6WithError(New("test")()),
	}
}

func testConfig(endpoint string) string {
	return fmt.Sprintf(`
provider "hikvision" {
  endpoint = %q
  password = "nvr-secret"
}

resource "hikvision_time" "t" {
  time_zone = "CST-5:30:00"
}

resource "hikvision_ip_camera" "d1" {
  channel    = 1
  name       = "Front Gate"
  ip_address = "192.0.2.6"
  port       = 8000
  password   = "cam-secret"
}

resource "hikvision_event_trigger" "vmd1" {
  trigger_id           = "VMD-1"
  notification_methods = ["beep"]
  record_channels      = [1]
  depends_on           = [hikvision_ip_camera.d1]
}

resource "hikvision_record_schedule" "c1" {
  channel = 1
  enabled = true
  mode    = "CMR"

  depends_on = [hikvision_ip_camera.d1]
}

resource "hikvision_isapi_setting" "ssh" {
  path   = "/ISAPI/System/Network/ssh"
  values = { enabled = "false" }
}
`, endpoint)
}

func check(f *fakeNVR, fn func(f *fakeNVR) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		return fn(f)
	}
}

func docHas(path, sub string) func(*fakeNVR) error {
	return func(f *fakeNVR) error {
		if !strings.Contains(f.docs[path], sub) {
			return fmt.Errorf("%s does not contain %q:\n%s", path, sub, f.docs[path])
		}
		return nil
	}
}

func TestLifecycle(t *testing.T) {
	f := newFakeNVR()
	srv := httptest.NewServer(f)
	defer srv.Close()
	cfg := testConfig(srv.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{
			{ // 1. converge a fresh device
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hikvision_time.t", "time_zone", "CST-5:30:00"),
					resource.TestCheckResourceAttr("hikvision_time.t", "time_mode", "manual"), // unmanaged, recorded
					resource.TestCheckResourceAttr("hikvision_ip_camera.d1", "model", "DS-FAKE"),
					resource.TestCheckResourceAttr("hikvision_record_schedule.c1", "mode", "CMR"),
					resource.TestCheckResourceAttr("hikvision_event_trigger.vmd1", "record_channels.0", "1"),
					check(f, func(f *fakeNVR) error {
						if f.passwords["1"] != "cam-secret" {
							return fmt.Errorf("camera password not sent, got %q", f.passwords["1"])
						}
						return nil
					}),
					check(f, docHas("/ISAPI/Event/triggers/VMD-1", "<dynVideoInputID>1</dynVideoInputID>")),
					check(f, docHas("/ISAPI/Event/triggers/VMD-1", "<notificationMethod>beep</notificationMethod>")),
					check(f, docHas("/ISAPI/ContentMgmt/record/tracks/101", "<enableSchedule>true</enableSchedule>")),
					check(f, docHas("/ISAPI/System/Network/ssh", "<enabled>false</enabled>")),
				),
			},
			{ // 2. an unmanaged setting drifts on the device: no diff
				PreConfig: func() { f.set("/ISAPI/System/time", "timeMode", "NTP") },
				Config:    cfg,
				PlanOnly:  true,
			},
			{ // 3. a managed setting drifts: the plan wants to fix it
				PreConfig:          func() { f.set("/ISAPI/System/time", "timeZone", "CST-8:00:00") },
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{ // 4. reset (cameras gone, so their channel documents answer Invalid Operation), on firmware that only creates channels via POST: apply restores everything
				PreConfig: func() {
					f.factoryReset()
					f.mu.Lock()
					f.rejectPutCreate = true
					f.mu.Unlock()
				},
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					check(f, func(f *fakeNVR) error {
						if _, ok := f.cams["1"]; !ok || f.passwords["1"] != "cam-secret" {
							return fmt.Errorf("camera not re-added with its password")
						}
						return nil
					}),
					check(f, docHas("/ISAPI/System/time", "CST-5:30:00")),
					check(f, docHas("/ISAPI/System/Network/ssh", "<enabled>false</enabled>")),
				),
			},
			{ // 5. import works and matches
				ResourceName:            "hikvision_ip_camera.d1",
				ImportState:             true,
				ImportStateId:           "1",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}

func TestNoopApplyDoesNotWrite(t *testing.T) {
	f := newFakeNVR()
	srv := httptest.NewServer(f)
	defer srv.Close()
	cfg := testConfig(srv.URL)
	var after int
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{
			{Config: cfg, Check: check(f, func(f *fakeNVR) error { after = f.puts; return nil })},
			{Config: cfg, Check: check(f, func(f *fakeNVR) error {
				if f.puts != after {
					return fmt.Errorf("re-apply wrote %d times", f.puts-after)
				}
				return nil
			})},
		},
	})
}

func TestRecordInNotificationMethodsIsRejected(t *testing.T) {
	f := newFakeNVR()
	f.cams["1"] = etree.NewDocument()
	_ = f.cams["1"].ReadFromString(`<InputProxyChannel><id>1</id><name>c</name></InputProxyChannel>`) // channel 1 exists
	srv := httptest.NewServer(f)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "hikvision" {
  endpoint = %q
  password = "x"
}
resource "hikvision_event_trigger" "bad" {
  trigger_id           = "VMD-1"
  notification_methods = ["record"]
}`, srv.URL),
			ExpectError: regexp.MustCompile(`record_channels`),
		}},
	})
}

func activationConfig(endpoint string) string {
	return fmt.Sprintf(`
provider "hikvision" {
  endpoint = %q
  password = "nvr-secret"
}

resource "hikvision_activation" "this" {}

resource "hikvision_ip_camera" "d1" {
  channel    = 1
  name       = "Front Gate"
  ip_address = "192.0.2.6"
  password   = "cam-secret"
  depends_on = [hikvision_activation.this]
}

resource "hikvision_time" "t" {
  time_zone  = "CST-5:30:00"
  depends_on = [hikvision_activation.this]
}

resource "hikvision_isapi_setting" "ssh" {
  path       = "/ISAPI/System/Network/ssh"
  values     = { enabled = "false" }
  depends_on = [hikvision_activation.this]
}
`, endpoint)
}

func TestActivationAfterFactoryReset(t *testing.T) {
	f := newFakeNVR()
	srv := httptest.NewServer(f)
	defer srv.Close()
	cfg := activationConfig(srv.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{
			{ // 1. already activated: activation only verifies the login
				Config: cfg,
				Check: check(f, func(f *fakeNVR) error {
					if f.adminPass != "" {
						return fmt.Errorf("activated an already active device")
					}
					return nil
				}),
			},
			{ // 2. full factory reset: plan works without credentials and wants to recreate
				PreConfig:          f.fullReset,
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{ // 3. apply activates with the provider password, then restores the rest
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					check(f, func(f *fakeNVR) error {
						if !f.activated || f.adminPass != "nvr-secret" {
							return fmt.Errorf("activation: activated=%v password=%q", f.activated, f.adminPass)
						}
						if _, ok := f.cams["1"]; !ok || f.passwords["1"] != "cam-secret" {
							return fmt.Errorf("camera not re-added")
						}
						return nil
					}),
					check(f, docHas("/ISAPI/System/time", "CST-5:30:00")),
					check(f, docHas("/ISAPI/System/Network/ssh", "<enabled>false</enabled>")),
				),
			},
		},
	})
}

func TestActivationPasswordLength(t *testing.T) {
	if _, err := isapi.EncryptActivationPassword(make([]byte, 16), strings.Repeat("a", 32), "short"); err != nil {
		t.Fatal(err) // encoding itself accepts any length; the 8-16 limit is enforced in Activate
	}
}

// Like the real NVR: no PUT-create, POST takes the lowest free slot, names are applied late. Five cameras created in one apply must land in their slots.
func TestParallelCameraCreateOnPostOnlyFirmware(t *testing.T) {
	f := newFakeNVR()
	f.rejectPutCreate = true
	srv := httptest.NewServer(f)
	defer srv.Close()
	slotPoll = 200 * time.Millisecond
	cfg := fmt.Sprintf(`
provider "hikvision" {
  endpoint = %q
  password = "nvr-secret"
}
locals {
  ips = ["192.0.2.6", "192.0.2.5", "192.0.2.2", "192.0.2.3", "192.0.2.7"]
}
resource "hikvision_ip_camera" "c" {
  count      = 5
  channel    = count.index + 1
  name       = "CAM ${count.index + 1}"
  ip_address = local.ips[count.index]
  password   = "cam-secret"
}`, srv.URL)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{{
			Config: cfg,
			Check: check(f, func(f *fakeNVR) error {
				want := map[string]string{"1": "192.0.2.6", "2": "192.0.2.5", "3": "192.0.2.2", "4": "192.0.2.3", "5": "192.0.2.7"}
				for id, ip := range want {
					c := f.cams[id]
					if c == nil {
						return fmt.Errorf("slot %s empty", id)
					}
					got := c.Root().SelectElement("sourceInputPortDescriptor").SelectElement("ipAddress").Text()
					if got != ip {
						return fmt.Errorf("slot %s has %s, want %s", id, got, ip)
					}
				}
				return nil
			}),
		}},
	})
}

// A gap in the channel numbers cannot be created on POST-only firmware: fail clearly instead of putting the camera in the wrong slot.
func TestCameraGapFailsClearly(t *testing.T) {
	f := newFakeNVR()
	f.rejectPutCreate = true
	srv := httptest.NewServer(f)
	defer srv.Close()
	slotPoll, slotWait = 100*time.Millisecond, 1*time.Second
	defer func() { slotWait = 90 * time.Second }()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "hikvision" {
  endpoint = %q
  password = "nvr-secret"
}
resource "hikvision_ip_camera" "c3" {
  channel    = 3
  name       = "Gap"
  ip_address = "192.0.2.9"
  password   = "cam-secret"
}`, srv.URL),
			ExpectError: regexp.MustCompile(`slot 1 is still free`),
		}},
	})
}
