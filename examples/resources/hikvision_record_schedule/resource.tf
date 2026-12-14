resource "hikvision_record_schedule" "front_gate" {
  channel             = 1
  enabled             = true
  mode                = "CMR" # continuous; "MOTION" for motion-only
  record              = true
  pre_record_seconds  = 5
  post_record_seconds = 30
  save_audio          = false

  depends_on = [hikvision_ip_camera.front_gate]
}
