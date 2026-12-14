# Agent instructions

For coding agents (Claude Code, Codex, Cursor, ...) working with this
repository. Two jobs: **setting up the provider** for someone's NVR, and
**developing** the provider.

## Hard rules

* Never run `apply`, `destroy`, `import` into shared state, or any write to a
  device (PUT/POST/DELETE, activation) without the user's explicit go-ahead for
  that specific action. `plan`, `GET` requests and `make test` are fine.
* Never print, log, commit or paste device passwords, Hik-Connect verification
  codes, camera serial numbers or state files. Read secrets from the user's
  secret store into environment variables; redact XML before showing it.
* Hikvision locks an account (and the client IP, ~30 min) after a few failed
  logins. Never retry a rejected password or loop over guesses.
* Only touch devices the user owns and has asked you to manage.

## Setting the provider up for a user

1. **Find the NVR.** On the user's LAN, Hikvision devices answer SADP discovery
   (UDP multicast to 239.255.255.250:37020) and serve ISAPI on port 80 (8000 is
   the SDK port, 554 RTSP). `GET /SDK/activateStatus` needs no login and says
   whether the device is activated.
2. **Identify it.** With the password: `GET /ISAPI/System/deviceInfo` (model,
   firmware). Compare with `docs/guides/supported-devices.md`; tell the user if
   their model/firmware is unverified.
3. **Store secrets** in the user's existing secret mechanism (SOPS, Vault,
   1Password, CI secrets, `TF_VAR_*`). Never in plain `*.tfvars` in git.
4. **Start from `examples/complete-nvr/`.** Fill `local.cameras` from the NVR's
   current channels (`GET /ISAPI/ContentMgmt/InputProxy/channels`), keeping its
   channel numbers; they must be contiguous.
5. **Adopt, don't overwrite.** Import existing settings (import IDs are in each
   resource's docs) or rely on create being read-modify-write, then run `plan`.
   The first plan should show only the changes the user actually wants;
   anything else means the config does not yet match the device - fix the
   config, not the device.
6. **Show the plan, get confirmation, then apply.** Afterwards `plan` must say
   "No changes".
7. **Point out what is not covered**: HDD overwrite (no ISAPI endpoint on
   tested firmware), the Hik-Connect app binding, and the need for an encrypted
   state backend.

Useful facts:
* Time zone strings are POSIX with the sign inverted: UTC+05:30 = `CST-5:30:00`.
* Prefer `time_mode = "NTP"` with `hikvision_hik_connect.time_sync = false`.
* Event trigger IDs: `VMD-<ch>`, `videoloss-<ch>`, `tamper-<ch>`, `diskfull`,
  `diskerror`, `nicbroken`, `ipconflict`, `illaccess`, `recordingfailure`.
  `notification_methods = ["center"]` sends push notifications to the app.
* Stream IDs: channel * 100 + 1 (main) / + 2 (sub). `max_frame_rate` is fps x 100.

## Developing the provider

```bash
make build && make test && make lint   # all must pass before you finish
make generate                          # after schema or example changes; commit docs/
```

`make test` needs `terraform` or `tofu` on PATH; for tofu also set
`TF_ACC_TERRAFORM_PATH=$(command -v tofu) TF_ACC_PROVIDER_HOST=registry.opentofu.org`.

Architecture (details in CONTRIBUTING.md):
* `internal/isapi/` - HTTP client (digest auth, serialised requests, GET
  retries, fail-fast after a 401, 403-means-unactivated detection), XML path
  helpers, activation handshake.
* `internal/provider/docresource.go` - the generic engine. Most resources are
  just a `docSpec` in `specs.go`: URL + attribute-to-element-path table.
* Read-modify-write is the core invariant: never build a settings document
  from scratch; GET it, change configured elements, PUT it back.
* Any new behaviour needs a lifecycle test against the fake NVR in
  `provider_test.go`; model real firmware quirks in the fake (see the
  POST-lowest-free-slot and delayed-name behaviour).
* Device facts you rely on must be verified on a device (GET only) and recorded
  in `templates/guides/supported-devices.md.tmpl`.
* Update `CHANGELOG.md` under "Unreleased".
