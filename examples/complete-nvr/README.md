# Complete NVR

A full, recoverable configuration for an NVR with IP cameras: activation,
cameras, encoding, continuous recording, motion and exception linkage, NTP and
hardening. One `apply` restores all of it after a factory reset.

| File | Contents |
|---|---|
| `versions.tf` | Provider requirement |
| `variables.tf` | Endpoint and secrets |
| `activation.tf` | Activates a reset NVR; every resource depends on it |
| `cameras.tf` | Camera inventory (`local.cameras`) and channels |
| `streams.tf` | Main/sub stream encoding per camera model |
| `storage.tf` | Recording schedules |
| `events.tf` | Motion → record; video loss and exceptions → push |
| `system.tf` | Time zone and NTP |
| `network.tf` | Hik-Connect platform access |
| `security.tf` | SSH and UPnP off |

```bash
cp terraform.tfvars.example terraform.tfvars   # fill in, keep it out of git
terraform init
terraform plan      # read-only: shows what differs on the NVR
terraform apply
```

To adopt an NVR that is already configured, import first so the first plan is
a real diff (see each resource's import section in the docs), or simply apply:
creates are read-modify-write, and existing camera channels are adopted.

Keep camera channel numbers contiguous (1, 2, 3, ...): some firmware only
creates cameras into the lowest free slot, so a gap cannot be restored after a
reset.
