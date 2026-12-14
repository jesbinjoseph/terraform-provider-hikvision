# Motion on channel 1 records channel 1.
resource "hikvision_event_trigger" "front_gate_motion" {
  trigger_id           = "VMD-1"
  record_channels      = [1]
  notification_methods = []
}

# A camera goes offline: push notification to the Hik-Connect app.
resource "hikvision_event_trigger" "front_gate_video_loss" {
  trigger_id           = "videoloss-1"
  notification_methods = ["center"]
}

# Disk errors: buzzer and push.
resource "hikvision_event_trigger" "disk_error" {
  trigger_id           = "diskerror"
  notification_methods = ["beep", "center"]
}
