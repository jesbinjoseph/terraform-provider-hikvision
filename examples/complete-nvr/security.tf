resource "hikvision_isapi_setting" "ssh" {
  path   = "/ISAPI/System/Network/ssh"
  values = { enabled = "false" }

  depends_on = [hikvision_activation.this]
}

resource "hikvision_isapi_setting" "upnp" {
  path   = "/ISAPI/System/Network/UPnP"
  values = { enabled = "false" }

  depends_on = [hikvision_activation.this]
}
