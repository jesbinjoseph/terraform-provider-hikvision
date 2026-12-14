data "hikvision_device_info" "nvr" {}

output "nvr" {
  value = "${data.hikvision_device_info.nvr.model} ${data.hikvision_device_info.nvr.firmware_version}"
}
