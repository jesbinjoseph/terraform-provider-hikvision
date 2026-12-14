terraform {
  required_version = ">= 1.5.0"

  required_providers {
    hikvision = {
      source  = "jesbinjoseph/hikvision"
      version = "~> 0.1"
    }
  }
}

provider "hikvision" {
  endpoint = var.nvr_endpoint
  username = "admin"
  password = var.nvr_password
}
