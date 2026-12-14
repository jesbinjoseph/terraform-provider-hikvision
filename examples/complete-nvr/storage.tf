resource "hikvision_record_schedule" "this" {
  for_each = local.cameras

  channel             = tonumber(each.key)
  enabled             = true
  mode                = "CMR"
  record              = true
  pre_record_seconds  = 5
  post_record_seconds = 30
  save_audio          = false

  depends_on = [hikvision_ip_camera.this]
}
