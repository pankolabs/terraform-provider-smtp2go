# Terraform provider for SMTP2GO

Manage SMTP2GO sender domains with Terraform or OpenTofu. The provider returns the DKIM and return-path CNAMEs for your DNS provider and can wait for SMTP2GO to confirm both records.

## Install v0.1.0

Download the ZIP for your platform and the SHA256SUMS file from [GitHub Releases](https://github.com/pankolabs/terraform-provider-smtp2go/releases/tag/v0.1.0). This release uses a filesystem mirror. The provider address below identifies the package in that mirror.

On Linux AMD64, run these commands in the download directory.

```sh
sha256sum --ignore-missing -c terraform-provider-smtp2go_0.1.0_SHA256SUMS
dir="$HOME/.terraform.d/plugins/registry.terraform.io/pankolabs/smtp2go"
mkdir -p "$dir"
cp terraform-provider-smtp2go_0.1.0_linux_amd64.zip "$dir/"
```

Set `SMTP2GO_API_KEY` in your environment. Grant access to `/domain/view` for reads, `/domain/add` for registration, `/domain/verify` for verification and `/domain/remove` only if you intend to allow removal.

```hcl
terraform {
  required_providers {
    smtp2go = {
      source  = "registry.terraform.io/pankolabs/smtp2go"
      version = "0.1.0"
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

## Development

Run `go test ./...` and `go vet ./...`. Tests use a fake HTTP transport. Build the release archives with `sh release.sh 0.1.0` using Go 1.27.3, zip and GNU coreutils.

Use example domains and synthetic API responses in issues and pull requests. Keep API keys, state files, plans and debug logs private.

This community provider is licensed under [MPL 2.0](LICENSE).
