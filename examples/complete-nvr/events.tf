resource "hikvision_event_trigger" "motion" {
  for_each = local.cameras

  trigger_id           = "VMD-${each.key}"
  record_channels      = [tonumber(each.key)]
  notification_methods = []

  depends_on = [hikvision_ip_camera.this]
}

resource "hikvision_event_trigger" "video_loss" {
  for_each = local.cameras

  trigger_id           = "videoloss-${each.key}"
  notification_methods = ["center"]

  depends_on = [hikvision_ip_camera.this]
}

resource "hikvision_event_trigger" "exception" {
  for_each = {
    diskerror        = ["beep", "center"]
    ipconflict       = ["beep", "center"]
    recordingfailure = ["beep", "center"]
    illaccess        = ["center"]
  }

  trigger_id           = each.key
  notification_methods = each.value

  depends_on = [hikvision_activation.this]
}
