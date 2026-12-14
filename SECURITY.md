# Security Policy

## Reporting a vulnerability

Please report vulnerabilities in this provider privately through
[GitHub Security Advisories](https://github.com/jesbinjoseph/terraform-provider-hikvision/security/advisories/new),
not in public issues. You will get an acknowledgement within a week.

Vulnerabilities in Hikvision devices or firmware themselves should go to
Hikvision's PSIRT, not here.

## How the provider handles secrets

* Passwords and the Hik-Connect verification code are marked sensitive in the
  schema, so Terraform/OpenTofu redact them in plans and logs. They are still
  stored in state: use an encrypted backend (or OpenTofu state encryption).
* The provider never logs request bodies.
* After the device rejects a login once, the provider stops sending
  credentials for the rest of the run, so a wrong password cannot lock the
  device account.

## Deployment guidance

ISAPI is a LAN management interface. Do not expose NVRs or cameras to the
internet; run Terraform/OpenTofu from a machine on the same network (or over a
VPN). `http://` endpoints send digest-authenticated but unencrypted traffic;
use `https://` (with `insecure_skip_verify` for the self-signed certificate)
where the device supports it.
