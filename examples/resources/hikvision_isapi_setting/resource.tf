# Escape hatch for settings without a typed resource: GET the document,
# set the listed elements (paths relative to the root element), PUT it back.
resource "hikvision_isapi_setting" "ssh" {
  path   = "/ISAPI/System/Network/ssh"
  values = { enabled = "false" }
}

resource "hikvision_isapi_setting" "upnp" {
  path   = "/ISAPI/System/Network/UPnP"
  values = { enabled = "false" }
}
