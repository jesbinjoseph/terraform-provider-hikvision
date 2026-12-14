resource "hikvision_ip_camera" "front_gate" {
  channel    = 1 # keep channels contiguous: some firmware only creates into the lowest free slot
  name       = "Front Gate"
  ip_address = "192.168.1.101"
  port       = 8000
  protocol   = "HIKVISION"
  username   = "admin"
  password   = var.camera_password

  depends_on = [hikvision_activation.this]
}
