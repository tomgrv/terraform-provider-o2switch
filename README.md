<!-- @format -->

# Terraform provider for o2switch

Manage an [o2switch](https://www.o2switch.fr) hosting account with Terraform: domains, DNS, email, databases, SSL certificates, files, cron jobs, applications and the o2switch SSH firewall whitelist.

## Quick start

1. In cPanel, open **Manage API Tokens** and create a token with an expiry date.
2. Export the connection settings. The server name is shown in cPanel.

    ```sh
    export O2SWITCH_HOST="server.o2switch.net"
    export O2SWITCH_USERNAME="account"
    export O2SWITCH_API_TOKEN="token"
    export O2SWITCH_API_TOKEN_NAME="terraform" # protects this token from its own resources
    ```

3. Build and install the provider. It is not on the Terraform Registry yet.

    ```sh
    go install .
    cat > ~/.o2switch.tfrc << EOF
    provider_installation {
      dev_overrides { "tomgrv/o2switch" = "$(go env GOPATH)/bin" }
      direct {}
    }
    EOF
    export TF_CLI_CONFIG_FILE=~/.o2switch.tfrc
    ```

    With this setting, skip `terraform init`.

4. Write a configuration, then run `terraform plan`.

    ```terraform
    terraform {
      required_providers {
        o2switch = { source = "tomgrv/o2switch" }
      }
    }

    provider "o2switch" {}

    data "o2switch_account" "current" {}

    resource "o2switch_dns_record" "app" {
      zone = data.o2switch_account.current.primary_domain
      name = "app"
      type = "A"
      ttl  = 14400
      data = [data.o2switch_account.current.ip_address]
    }

    resource "o2switch_ssh_whitelist" "office" {
      address = "203.0.113.10"
    }
    ```

## Resources

Every resource has a page in [`docs/resources`](./docs/resources) with an example and its import command.

| Area          | Resources (`o2switch_` prefix)                                                                                                                                                                                                                                                          |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| o2switch      | `ssh_whitelist`                                                                                                                                                                                                                                                                         |
| Domains       | `addon_domain`, `domain_alias`, `subdomain`, `redirect`, `https_redirect`                                                                                                                                                                                                               |
| DNS           | `dns_record`, `dynamic_dns`                                                                                                                                                                                                                                                             |
| Email         | `email_account`, `email_account_suspension`, `email_forwarder`, `email_domain_forwarder`, `email_default_address`, `email_auto_responder`, `email_filter`, `account_email_filter`, `email_mailing_list`, `email_routing`, `boxtrapper_settings`, `spam_preference`, `calendar_delegate` |
| Databases     | `mysql_database`, `mysql_user`, `mysql_remote_host`, `postgresql_database`, `postgresql_user`                                                                                                                                                                                           |
| SSL           | `ssl_certificate`, `ssl_csr`, `ssl_installation`, `autossl_exclusion`                                                                                                                                                                                                                   |
| Files         | `filesystem_directory`, `filesystem_text_file`, `directory_index`, `directory_privacy`, `directory_privacy_user`, `ftp_account`, `git_repository`                                                                                                                                       |
| Applications  | `cron_job`, `passenger_application`, `apache_handler`, `mime_type`                                                                                                                                                                                                                      |
| Security      | `api_token`, `ip_block`, `modsecurity_domain`, `gpg_public_key`                                                                                                                                                                                                                         |
| Account       | `locale`, `log_settings`, `notification_preferences`                                                                                                                                                                                                                                    |
| Anything else | `uapi_call`                                                                                                                                                                                                                                                                             |

The [data sources](./docs/data-sources) read the same objects, list most of them, and add `account`, `dns_zone`, `resource_usage` and `uapi_call`.

## Features without a resource

`o2switch_uapi_call` runs any function of the [cPanel UAPI](https://api.docs.cpanel.net). The data source accepts read-only functions only. The resource runs a function once, and needs `allow_destructive = true` when the function name suggests a deletion.

The PHP version selector of o2switch is not covered: o2switch does not document an API for it.

## Troubleshooting

- **HTTP 401 or 403**: the token is expired, revoked or wrong.
- **"already exists"**: the object was created outside Terraform. Import it with the command of its documentation page.
- **SSH whitelist refused**: o2switch allows five exceptions per account. `o2switch_ssh_whitelist` (data source) shows the slots in use.
- Protect the Terraform state: it can hold passwords and tokens.

## Contributing

Target `develop`. Go and Terraform are required.

```sh
go test ./...     # mock servers only, no account needed
go generate ./... # after a change to a schema or an example
```

Tests that need `TF_ACC=1` create and delete real objects. Never run them against an account you use.

To publish a version, set the `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` secrets in the `production` environment, then run the `Release Prod` workflow. It computes the version from the commit messages (GitVersion), updates `CHANGELOG.md`, merges `develop` into `main` and creates the tag. `Publish Provider` then builds and signs the binaries. Do not create version tags by hand.

## License

The provider derives from [terraform-provider-cpanel](https://github.com/LoicBoursin/terraform-provider-cpanel) (MPL-2.0) and uses the function index of [o2switch-cli](https://github.com/pyxl-dev/o2switch-cli) (MIT). See [`NOTICE`](./NOTICE) for which license applies to which file.
