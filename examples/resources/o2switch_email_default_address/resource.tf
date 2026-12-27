resource "o2switch_email_default_address" "main" {
  domain     = "example.com"
  action     = "forward"
  forward_to = "contact@example.com"
}
