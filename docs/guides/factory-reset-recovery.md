---
page_title: "Factory-reset recovery"
subcategory: ""
description: |-
  Restore a reset NVR (activation, cameras, settings) with one apply.
---

# Factory-reset recovery

A factory reset (or a configuration lost to a power cut) leaves an NVR
unactivated: no admin password, no cameras, default settings. The cameras keep
their own configuration; only the NVR side is lost.

## Set up once

1. Add `hikvision_activation` and make every other resource depend on it,
   directly or through `hikvision_ip_camera`:

   ```hcl
   resource "hikvision_activation" "this" {}

   resource "hikvision_ip_camera" "this" {
     # ...
     depends_on = [hikvision_activation.this]
   }
   ```

2. Keep camera channel numbers contiguous (1, 2, 3, ...).
3. Keep the admin password (8-16 characters) in a secret store; it is used
   both to log in and to activate.

The [`complete-nvr` example](https://github.com/jesbinjoseph/terraform-provider-hikvision/tree/main/examples/complete-nvr)
is wired this way.

## After a reset

```bash
terraform plan    # every resource shows as "create", starting with hikvision_activation
terraform apply
```

Apply activates the device with the provider password (the same ISAPI
challenge handshake the vendor tools use), verifies that a login works,
re-adds the cameras in channel order, and restores every setting.

If the NVR came back on its factory address (often `192.168.1.64`) instead of
your LAN address, find it with Hikvision's SADP tool, give it an address on
your network (or enable DHCP), and update the provider endpoint.

## What is not restored

Settings that have no ISAPI endpoint on your firmware (on the DS-7608NI-K1:
HDD overwrite) and the device's binding in the Hik-Connect app, which is tied
to the cloud account. Check both after a reset.
