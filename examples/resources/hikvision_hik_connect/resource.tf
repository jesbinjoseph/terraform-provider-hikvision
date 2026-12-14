resource "hikvision_hik_connect" "this" {
  enabled           = true
  server            = "litedev.hik-connect.com" # regional servers exist, e.g. litedev.ind.hik-connect.com
  verification_code = var.hik_connect_verification_code
  stream_encryption = true
  time_sync         = false # prefer NTP (hikvision_time)
}
