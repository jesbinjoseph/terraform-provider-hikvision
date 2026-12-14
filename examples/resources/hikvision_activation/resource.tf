# Activates a factory-new or factory-reset device with the provider's password,
# or verifies the login on an activated one. Make other resources depend on it
# so that a single apply can recover a reset device.
resource "hikvision_activation" "this" {}
