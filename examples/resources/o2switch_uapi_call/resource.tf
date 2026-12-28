# Enable DKIM on a domain, and disable it on destruction.
resource "o2switch_uapi_call" "dkim" {
  module             = "EmailAuth"
  function           = "enable_dkim"
  parameters         = { domain = "example.com" }
  destroy_function   = "disable_dkim"
  destroy_parameters = { domain = "example.com" }
}
