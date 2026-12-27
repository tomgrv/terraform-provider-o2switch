terraform {
  required_providers {
    o2switch = {
      source = "tomgrv/o2switch"
    }
  }
}

# Set O2SWITCH_API_TOKEN in the environment.
provider "o2switch" {
  host     = "server.o2switch.net"
  username = "account"
}
