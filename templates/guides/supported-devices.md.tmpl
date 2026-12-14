---
page_title: "Supported devices"
subcategory: ""
description: |-
  Devices and firmware the provider has been verified on, and known firmware behaviours.
---

# Supported devices

ISAPI differs between models and firmware versions. The provider is built to
tolerate that (read-modify-write keeps fields it does not know), but only the
combinations below have been verified. Reports for other devices are welcome:
open a "Device support report" issue.

## Verified

| Device | Type | Firmware | Status |
|---|---|---|---|
| DS-7608NI-K1 | NVR, 8 channels | V4.72.107 build 220914 | All resources and the data source verified, including activation and a full factory-reset recovery |
| DS-2CD1027G0-L | 2 MP IP camera, behind the NVR | V5.7.12 build 220819 | `hikvision_ip_camera`, `hikvision_stream` (proxied through the NVR) |
| DS-2CD1047G0-L | 4 MP IP camera, behind the NVR | V5.7.3 build 220315 | `hikvision_ip_camera`, `hikvision_stream` (proxied through the NVR) |

Terraform >= 1.5 and OpenTofu >= 1.6 are supported (CI runs the lifecycle
tests on both).

## Known firmware behaviour (DS-7608NI-K1, V4.72.107)

* **Camera channels:** `PUT` on an empty channel is refused; `POST` ignores the
  requested channel and uses the lowest free slot, and applies the camera name
  a moment after acknowledging. The provider therefore creates cameras one at a
  time, in channel order, and waits for the name. Keep channel numbers
  contiguous: a gap cannot be re-created after a reset.
* **Unactivated device:** every authenticated request returns HTTP 403;
  `/SDK/activateStatus` reports `false`. Resources read as absent, so the plan
  shows creates that run after `hikvision_activation`.
* **Time:** with Hik-Connect `time_sync = true` the device sets `time_mode` to
  `platform` itself. Combined with a time zone change this was seen to leave
  the clock hours off; prefer NTP.
* **Not available over ISAPI:** HDD overwrite, and configuration-file export
  (`/ISAPI/System/configurationData` returns 403 `invalidOperation`, also from
  the device's own web UI).
* **Record schedules** use the default layout of one all-day block per weekday;
  `mode` is applied to all blocks.
