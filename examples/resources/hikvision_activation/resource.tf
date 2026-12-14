# Make other resources depend on it so one apply recovers a factory-reset device.
resource "hikvision_activation" "this" {}
