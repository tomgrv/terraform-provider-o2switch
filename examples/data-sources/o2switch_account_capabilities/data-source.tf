data "o2switch_account_capabilities" "current" {}

locals {
  passenger_available = data.o2switch_account_capabilities.current.features["passengerapps"]
}
