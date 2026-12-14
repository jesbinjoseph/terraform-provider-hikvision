resource "hikvision_ntp_server" "this" {
  addressing_format     = "hostname"
  host_name             = "pool.ntp.org"
  port                  = 123
  sync_interval_minutes = 60
}
