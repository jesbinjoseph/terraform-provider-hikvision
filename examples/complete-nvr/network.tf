resource "hikvision_hik_connect" "this" {
  enabled           = true
  verification_code = var.hik_connect_verification_code
  stream_encryption = true
  time_sync         = false # time comes from NTP

  depends_on = [hikvision_activation.this]
}
