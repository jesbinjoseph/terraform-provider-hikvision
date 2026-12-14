default: build

GO ?= go

.PHONY: build install lint fmt generate test testacc docs-check

build:
	$(GO) build -v ./...

# Installs into $GOBIN; point a dev_overrides block at it for local testing
# (see CONTRIBUTING.md).
install:
	$(GO) install -v ./...

lint:
	golangci-lint run

fmt:
	gofmt -s -w -e .
	terraform fmt -recursive ./examples/ 2>/dev/null || tofu fmt -recursive ./examples/

# Regenerates docs/ from the schema, examples/ and templates/.
generate:
	cd tools && $(GO) generate ./...

docs-check: generate
	git diff --exit-code -- docs/

# Unit and lifecycle tests. Lifecycle tests drive a real terraform/tofu
# binary against an in-memory fake NVR; no device is needed.
test:
	$(GO) test -v -count=1 -timeout=10m ./...

# Read-only acceptance tests against a real device you own:
#   HIKVISION_ENDPOINT=http://192.168.1.64 HIKVISION_PASSWORD=... make testacc
testacc:
	TF_ACC=1 $(GO) test -v -count=1 -timeout=10m -run '^TestAcc' ./internal/provider/
