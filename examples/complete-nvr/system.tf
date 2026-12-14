resource "hikvision_ntp_server" "this" {
  addressing_format     = "hostname"
  host_name             = "pool.ntp.org"
  port                  = 123
  sync_interval_minutes = 60

  depends_on = [hikvision_activation.this]
}

resource "hikvision_time" "this" {
  time_mode = "NTP"
  time_zone = var.time_zone

  depends_on = [hikvision_hik_connect.this, hikvision_ntp_server.this]
}
