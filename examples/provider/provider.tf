terraform {
  required_providers {
    hikvision = {
      source  = "jesbinjoseph/hikvision"
      version = "~> 0.1"
    }
  }
}

# Connection settings can also come from HIKVISION_ENDPOINT,
# HIKVISION_USERNAME and HIKVISION_PASSWORD.
provider "hikvision" {
  endpoint = "http://192.168.1.64" # the NVR on your LAN; ISAPI is not meant for the internet
  username = "admin"
  password = var.nvr_password
}

variable "nvr_password" {
  type      = string
  sensitive = true
}
