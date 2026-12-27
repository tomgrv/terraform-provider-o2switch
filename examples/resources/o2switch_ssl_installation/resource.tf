variable "private_key" {
  type      = string
  sensitive = true
}

resource "o2switch_ssl_installation" "main" {
  domain      = "example.com"
  certificate = file("${path.module}/example.com.crt")
  private_key = var.private_key
}
