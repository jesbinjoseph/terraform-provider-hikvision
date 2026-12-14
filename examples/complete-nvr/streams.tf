locals {
  profiles = {
    "2mp" = { width = 1920, height = 1080, kbps = 2048, fps = 2500 }
    "4mp" = { width = 2560, height = 1440, kbps = 3072, fps = 2000 }
  }

  # stream_id => settings; main = channel*100+1, sub = channel*100+2
  streams = merge([
    for ch, cam in local.cameras : {
      "${ch}01" = merge(local.profiles[cam.model], { smart_codec = true })
      "${ch}02" = { width = 640, height = 360, kbps = 512, fps = local.profiles[cam.model].fps, smart_codec = false }
    }
  ]...)
}

resource "hikvision_stream" "this" {
  for_each = local.streams

  stream_id        = tonumber(each.key)
  codec            = "H.265"
  width            = each.value.width
  height           = each.value.height
  bitrate_control  = "VBR"
  max_bitrate_kbps = each.value.kbps
  max_frame_rate   = each.value.fps
  smart_codec      = each.value.smart_codec

  depends_on = [hikvision_ip_camera.this]
}
