# Element paths are relative to the document's root element.
resource "hikvision_isapi_setting" "ssh" {
  path   = "/ISAPI/System/Network/ssh"
  values = { enabled = "false" }
}

resource "hikvision_isapi_setting" "upnp" {
  path   = "/ISAPI/System/Network/UPnP"
  values = { enabled = "false" }
}
