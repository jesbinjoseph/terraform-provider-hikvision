# Main stream (x01) and sub-stream (x02) of channel 1.
resource "hikvision_stream" "front_gate_main" {
  stream_id        = 101
  codec            = "H.265"
  width            = 1920
  height           = 1080
  bitrate_control  = "VBR"
  max_bitrate_kbps = 2048
  max_frame_rate   = 2500 # frames per second x 100
  smart_codec      = true # H.265+

  depends_on = [hikvision_ip_camera.front_gate]
}

resource "hikvision_stream" "front_gate_sub" {
  stream_id        = 102
  codec            = "H.265"
  width            = 640
  height           = 360
  max_bitrate_kbps = 512
  smart_codec      = false

  depends_on = [hikvision_ip_camera.front_gate]
}
