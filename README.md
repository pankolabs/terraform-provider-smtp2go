# Terraform provider for SMTP2GO

Manage SMTP2GO sender domains, API keys, SMTP users and webhooks with Terraform or OpenTofu. The provider returns the DKIM and return-path CNAMEs for your DNS provider and can wait for SMTP2GO to confirm both records.

## Install v0.4.1

Download the ZIP for your platform and the SHA256SUMS file from [GitHub Releases](https://github.com/pankolabs/terraform-provider-smtp2go/releases/tag/v0.4.1). This release uses a filesystem mirror. The provider address below identifies the package in that mirror.

On Linux AMD64, run these commands in the download directory.

```sh
sha256sum --ignore-missing -c terraform-provider-smtp2go_0.4.1_SHA256SUMS
dir="$HOME/.terraform.d/plugins/registry.terraform.io/pankolabs/smtp2go"
mkdir -p "$dir"
cp terraform-provider-smtp2go_0.4.1_linux_amd64.zip "$dir/"
```

Set `SMTP2GO_API_KEY` in your environment. Grant access to `/domain/view` for reads, `/domain/add` for registration, `/domain/verify` for verification and `/domain/remove` only if you intend to allow removal.

```hcl
terraform {
  required_providers {
    smtp2go = {
      source  = "registry.terraform.io/pankolabs/smtp2go"
      version = "0.4.1"
    }
  }
}

resource "smtp2go_sender_domain" "mail" {
  domain = "example.com"

  lifecycle {
    prevent_destroy = true
  }
}

output "sender_cnames" {
  value = {
    (smtp2go_sender_domain.mail.dkim_name)        = smtp2go_sender_domain.mail.dkim_value
    (smtp2go_sender_domain.mail.return_path_name) = smtp2go_sender_domain.mail.return_path_value
  }
}
```

Run `terraform init` and review `terraform plan`. For OpenTofu, use `tofu` in place of `terraform`. [Import existing domains](docs/resources/sender_domain.md) before applying. Publish both CNAMEs, then add [verification](docs/resources/sender_domain_verification.md).

## Manage API keys

Use [smtp2go_api_key](docs/resources/api_key.md) to create, import, update or revoke a key. The full child credential is sensitive and persists in state. Use encrypted storage or stick to read-only inventory.

## Audit API access

Use [smtp2go_permissions](docs/data-sources/permissions.md) to inspect the current key and [smtp2go_api_keys](docs/data-sources/api_keys.md) to review account permissions and sending limits. The account inventory requires `/api_keys/view`. Both data sources are read-only.

## API change alerts

On the first day of each month at 08:17 UTC, a GitHub-hosted runner compares
[SMTP2GO’s published API](https://developers.smtp2go.com/reference/general-api-resources)
with the fingerprints in `scripts/smtp2go.json`. It uses no mail account credentials.
The check opens an issue for new, removed or changed paths, shared settings or
a failed schema download. A different result triggers a comment on the open issue.
Close the issue after reviewing the changes.

Run `python3 scripts/check_api.py` to list affected paths. Review the upstream
definitions and update provider tests before running
`python3 scripts/check_api.py --refresh`. Commit the reviewed baseline.
The comparison ignores documentation and examples. It cannot detect undocumented
server behavior.

## Development

Run `go test ./...` and `go vet ./...`. Tests use a fake HTTP transport. Build the release archives with `sh release.sh 0.4.1` using Go 1.27.3, zip and GNU coreutils.

The tag workflow creates a draft. Verify the archives, sign the checksum file locally and attach the detached signature and public key before publishing.

Use example domains and synthetic API responses in issues and pull requests. Keep API keys, state files, plans and debug logs private.

This community provider is licensed under [MPL 2.0](LICENSE).

## Import existing settings

Use [key limits](docs/resources/api_key_limit.md) to manage a cap without putting a child credential in state. [SMTP users](docs/resources/smtp_user.md) start with edits and removal disabled on import. [Webhooks](docs/resources/webhook.md) require explicit sender filters.

Inspect [SMTP users](docs/data-sources/smtp_users.md), [webhooks](docs/data-sources/webhooks.md) and [account settings](docs/data-sources/account_inventory.md) without modifying them. For a dedicated reader, set `SMTP2GO_INVENTORY_KEY` to a read-only credential and select the alias on each data source or protected resource. The alias chooses a credential. SMTP2GO enforces its permissions.

```hcl
provider "smtp2go" {
  alias             = "reader"
  use_inventory_key = true
}

data "smtp2go_smtp_users" "current" {
  provider = smtp2go.reader
}
```
