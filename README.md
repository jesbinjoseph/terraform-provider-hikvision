# Terraform / OpenTofu Provider for Hikvision

[![Tests](https://github.com/jesbinjoseph/terraform-provider-hikvision/actions/workflows/test.yml/badge.svg)](https://github.com/jesbinjoseph/terraform-provider-hikvision/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Manage Hikvision network video recorders (NVRs) as code over ISAPI, the
HTTP/XML API built into Hikvision devices: cameras, stream encoding, recording
schedules, event actions, time, network, platform access and anything else
ISAPI exposes.

**Why:** NVRs lose their configuration on a factory reset, and sometimes after
a power cut. With this provider, one `apply` activates a reset NVR and restores
everything; in between, `plan` shows any change made in the web UI or the
mobile app.

```hcl
terraform {
  required_providers {
    hikvision = {
      source  = "jesbinjoseph/hikvision"
      version = "~> 0.1"
    }
  }
}

provider "hikvision" {
  endpoint = "http://192.168.1.64"
  password = var.nvr_password
}

resource "hikvision_activation" "this" {}

resource "hikvision_ip_camera" "front_gate" {
  channel    = 1
  name       = "Front Gate"
  ip_address = "192.168.1.101"
  password   = var.camera_password
  depends_on = [hikvision_activation.this]
}

resource "hikvision_record_schedule" "front_gate" {
  channel    = 1
  enabled    = true
  mode       = "CMR" # continuous
  depends_on = [hikvision_ip_camera.front_gate]
}
```

A complete, reset-proof configuration is in
[`examples/complete-nvr`](examples/complete-nvr).

## Resources

| Resource | Manages |
|---|---|
| [`hikvision_activation`](docs/resources/activation.md) | Activation of a factory-state device, login check |
| [`hikvision_ip_camera`](docs/resources/ip_camera.md) | IP cameras on NVR channels |
| [`hikvision_stream`](docs/resources/stream.md) | Main/sub stream encoding |
| [`hikvision_record_schedule`](docs/resources/record_schedule.md) | Recording schedule per channel |
| [`hikvision_event_trigger`](docs/resources/event_trigger.md) | Event linkage: motion, video loss, tamper, disk and network exceptions |
| [`hikvision_time`](docs/resources/time.md), [`hikvision_ntp_server`](docs/resources/ntp_server.md) | Time zone, time source, NTP |
| [`hikvision_network_interface`](docs/resources/network_interface.md) | IPv4 settings of the LAN port |
| [`hikvision_hik_connect`](docs/resources/hik_connect.md) | Hik-Connect / EZVIZ platform access |
| [`hikvision_isapi_setting`](docs/resources/isapi_setting.md) | Any ISAPI document (escape hatch) |
| [`hikvision_device_info`](docs/data-sources/device_info.md) (data source) | Model, serial, firmware |

Guides: [Factory-reset recovery](docs/guides/factory-reset-recovery.md) ·
[Supported devices](docs/guides/supported-devices.md)

## Supported devices

Verified on a **DS-7608NI-K1** NVR (firmware **V4.72.107 build 220914**) with
DS-2CD1027G0-L and DS-2CD1047G0-L cameras, including a full factory-reset
recovery. Other Hikvision NVRs with ISAPI are likely to work, since writes only
touch the elements you configure, but are unverified. Please
[report](https://github.com/jesbinjoseph/terraform-provider-hikvision/issues/new?template=device_support.yml)
what you find. Details and known firmware quirks:
[docs/guides/supported-devices.md](docs/guides/supported-devices.md).

Works with Terraform >= 1.5 and OpenTofu >= 1.6.

## How it behaves

* **Read-modify-write per document.** Only configured elements are changed;
  everything else the firmware returns is sent back untouched.
* **Managed vs recorded.** Attributes you set are enforced; the rest are only
  recorded in state.
* **Quiet re-applies.** If a document already matches, nothing is written, so
  cameras are not reconnected needlessly.
* **Lockout-safe.** Requests are serialised, reads are retried on transport
  errors, and after one rejected login no more credentials are sent.
* **Destroy** deletes cameras; for settings it only removes them from state.

## Security

ISAPI is a LAN management API. Keep NVRs and cameras off the internet and run
Terraform/OpenTofu from the same network or a VPN. Secrets are sensitive in
plans but stored in state: use an encrypted backend. See [SECURITY.md](SECURITY.md).

## Development

```bash
make build
make test        # unit + lifecycle tests against a fake NVR; needs terraform or tofu
make testacc     # read-only tests against a real device (HIKVISION_ENDPOINT, HIKVISION_PASSWORD)
make lint
make generate    # regenerate docs/
```

See [CONTRIBUTING.md](CONTRIBUTING.md). Coding agents: see [AGENTS.md](AGENTS.md).

## License

[MIT](LICENSE). Not affiliated with or endorsed by Hangzhou Hikvision Digital
Technology Co., Ltd.; "Hikvision" is their trademark.
