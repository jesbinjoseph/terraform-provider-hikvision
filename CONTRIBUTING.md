# Contributing

Thanks for helping! Bug reports, device-support reports and pull requests are
all welcome.

## Development setup

Requirements: Go (see `go.mod`), Terraform >= 1.5 or OpenTofu >= 1.6, and
optionally [golangci-lint](https://golangci-lint.run/).

```bash
make build      # compile
make test       # unit + lifecycle tests against a fake NVR (needs terraform or tofu on PATH)
make lint
make generate   # regenerate docs/ after schema or example changes
```

To try a local build in a configuration, install it and add a dev override to
your CLI config (`~/.terraformrc`, or a file named by `TF_CLI_CONFIG_FILE`):

```hcl
provider_installation {
  dev_overrides {
    "jesbinjoseph/hikvision" = "/path/to/your/GOBIN"
  }
  direct {}
}
```

## Project layout

| Path | What |
|---|---|
| `internal/isapi/` | ISAPI client: digest auth, XML read-modify-write helpers, activation handshake |
| `internal/provider/docresource.go` | Generic engine: a resource = one ISAPI document + attribute-to-element mappings |
| `internal/provider/specs.go` | The typed resources, as mapping tables |
| `internal/provider/*_resource.go` | Resources with custom logic (activation, generic setting) |
| `internal/provider/provider_test.go` | Fake NVR + lifecycle tests through the real CLI |
| `examples/`, `templates/`, `docs/` | Examples and generated documentation |

## Adding a setting

Most settings are a new entry in `docSpecs()` (`specs.go`): the document URL
and, per attribute, the element path relative to the root element. Get the
document from a device first (`curl --digest -u admin:... http://<nvr>/ISAPI/...`),
redact secrets and serial numbers, and add it to the fake NVR's `seed` so the
lifecycle tests cover it. Run `make generate` and commit the docs.

## Reporting device support

If you run the provider against a model or firmware not listed in
[docs/guides/supported-devices.md](docs/guides/supported-devices.md), please
open a "Device support report" issue with the model, firmware, and which
resources worked. Redact serial numbers, passwords and verification codes from
any XML you paste.

## Pull requests

* One logical change per PR, with tests (`make test` must pass).
* Update `CHANGELOG.md` under "Unreleased".
* Never commit real device credentials, serial numbers or state files.
