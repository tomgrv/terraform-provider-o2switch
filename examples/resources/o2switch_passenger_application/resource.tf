resource "o2switch_git_repository" "application" {
  name                       = "Example Passenger application"
  repository_root            = "applications/example"
  delete_contents_on_destroy = false
}

resource "o2switch_passenger_application" "application" {
  name            = "example"
  path            = o2switch_git_repository.application.repository_root
  domain          = "example.com"
  base_uri        = "/application"
  deployment_mode = "production"
  enabled         = false

  environment_variables = {
    APP_ENV = "production"
  }
}
