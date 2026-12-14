resource "hikvision_time" "this" {
  time_mode = "NTP"
  # POSIX-style with the sign inverted, as the device expects:
  # UTC+05:30 is "CST-5:30:00", UTC-05:00 is "EST+5:00:00".
  time_zone = "CST-5:30:00"
}
