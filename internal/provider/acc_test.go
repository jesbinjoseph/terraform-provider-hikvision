package provider

// Acceptance tests against a real device. They are skipped unless TF_ACC=1
// and HIKVISION_ENDPOINT / HIKVISION_PASSWORD point at a device you own:
//
//	TF_ACC=1 HIKVISION_ENDPOINT=http://192.168.1.64 HIKVISION_PASSWORD=... make testacc
//
// They only read (data source, import of settings); they never write.

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccPreCheck(t *testing.T) {
	t.Helper()
	for _, v := range []string{"HIKVISION_ENDPOINT", "HIKVISION_PASSWORD"} {
		if os.Getenv(v) == "" {
			t.Skipf("%s not set; skipping acceptance test against a real device", v)
		}
	}
}

func TestAccDeviceInfo(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{{
			Config: `
provider "hikvision" {}

data "hikvision_device_info" "this" {}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("data.hikvision_device_info.this", "model"),
				resource.TestCheckResourceAttrSet("data.hikvision_device_info.this", "firmware_version"),
			),
		}},
	})
}

// Importing settings and planning with no configured attributes must be a
// no-op: proves every modelled document parses on this device's firmware.
func TestAccImportSettingsReadOnly(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: factories(),
		Steps: []resource.TestStep{{
			Config: `
provider "hikvision" {}

import {
  to = hikvision_time.this
  id = "time"
}
resource "hikvision_time" "this" {}

import {
  to = hikvision_ntp_server.this
  id = "ntp_server"
}
resource "hikvision_ntp_server" "this" {}

import {
  to = hikvision_network_interface.this
  id = "network_interface"
}
resource "hikvision_network_interface" "this" {}
`,
			PlanOnly: true,
		}},
	})
}
