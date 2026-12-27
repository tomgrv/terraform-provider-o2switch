data "o2switch_uapi_call" "autossl_problems" {
  module   = "SSL"
  function = "get_autossl_problems"
}

output "autossl_problems" {
  value = jsondecode(data.o2switch_uapi_call.autossl_problems.result)
}
