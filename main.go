// Command terraform-provider-hikvision is a Terraform / OpenTofu provider that
// manages Hikvision NVRs over ISAPI.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/jesbinjoseph/terraform-provider-hikvision/internal/provider"
)

// version is set by GoReleaser at build time (-X main.version=...).
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/jesbinjoseph/hikvision",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
