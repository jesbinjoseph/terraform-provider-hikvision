data "hikvision_device_info" "nvr" {
  depends_on = [hikvision_activation.this]
}

output "nvr" {
  value = {
    model    = data.hikvision_device_info.nvr.model
    firmware = "${data.hikvision_device_info.nvr.firmware_version} ${data.hikvision_device_info.nvr.firmware_build}"
  }
}

output "cameras" {
  value = { for ch, c in hikvision_ip_camera.this : ch => "${c.name} ${c.ip_address} ${c.model}" }
}
