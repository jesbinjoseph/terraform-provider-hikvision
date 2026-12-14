# Changing the address moves the device away from the provider endpoint; update both together.
resource "hikvision_network_interface" "lan" {
  addressing_type = "static"
  ip_address      = "192.168.1.64"
  subnet_mask     = "255.255.255.0"
  gateway         = "192.168.1.1"
  primary_dns     = "192.168.1.1"
}
