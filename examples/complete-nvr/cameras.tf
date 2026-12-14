locals {
  # NVR channel => camera. Keep the keys contiguous.
  cameras = {
    "1" = { name = "Front Gate", ip = "192.168.1.101", model = "2mp" }
    "2" = { name = "Driveway", ip = "192.168.1.102", model = "4mp" }
    "3" = { name = "Back Yard", ip = "192.168.1.103", model = "2mp" }
  }
}

resource "hikvision_ip_camera" "this" {
  for_each = local.cameras

  channel    = tonumber(each.key)
  name       = each.value.name
  ip_address = each.value.ip
  port       = 8000
  protocol   = "HIKVISION"
  username   = "admin"
  password   = var.camera_password

  depends_on = [hikvision_activation.this]
}
