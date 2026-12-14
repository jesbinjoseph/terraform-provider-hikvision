variable "nvr_endpoint" {
  description = "Base URL of the NVR on the LAN."
  type        = string
  default     = "http://192.168.1.64"
}

variable "nvr_password" {
  description = "NVR admin password (8-16 characters). Also used to activate a reset NVR."
  type        = string
  sensitive   = true
}

variable "camera_password" {
  description = "Admin password of the IP cameras."
  type        = string
  sensitive   = true
}

variable "hik_connect_verification_code" {
  description = "Hik-Connect verification code (6-12 characters)."
  type        = string
  sensitive   = true
}

variable "time_zone" {
  description = "Device time zone, POSIX-style with the sign inverted (UTC+05:30 = CST-5:30:00, UTC-05:00 = EST+5:00:00)."
  type        = string
  default     = "CST-5:30:00"
}
