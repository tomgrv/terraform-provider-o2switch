data "o2switch_resource_usage" "current" {}

output "resource_usage" {
  value = {
    for metric in data.o2switch_resource_usage.current.metrics :
    metric.id => {
      usage   = metric.usage
      maximum = metric.maximum
    }
  }
}
