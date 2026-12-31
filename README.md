# SMTP2GO provider for OpenTofu and Terraform

Manage SMTP2GO sender domains, DNS verification, API keys, sending limits, SMTP users and webhooks. This community provider also reads account settings without sending mail.

[Provider reference](docs/index.md) · [Signed releases](https://github.com/pankolabs/terraform-provider-smtp2go/releases) · [License](LICENSE)

| Task | Start here |
| --- | --- |
| Set up a sending domain | [Register the domain](docs/resources/sender_domain.md), publish two CNAMEs with your DNS provider, then [verify them](docs/resources/sender_domain_verification.md). |
| Audit an existing account | Read [permissions](docs/data-sources/permissions.md), [API keys](docs/data-sources/api_keys.md), [SMTP users](docs/data-sources/smtp_users.md), [webhooks](docs/data-sources/webhooks.md) or [account totals](docs/data-sources/account_inventory.md). |
| Change a sending cap | [Import the limit](docs/resources/api_key_limit.md) without storing the full API key. |
| Issue or revoke a key | [Manage the key](docs/resources/api_key.md). **The full credential goes into state.** |
| Adopt existing settings | [Import SMTP users](docs/resources/smtp_user.md) with edits and deletion disabled, or [import a webhook](docs/resources/webhook.md) with explicit sender filters. |

## Installation

Use the [signed v0.4.1 release](https://github.com/pankolabs/terraform-provider-smtp2go/releases/tag/v0.4.1) and a local filesystem mirror. The source address below identifies the package in the mirror. You don't need a registry login.

On Linux AMD64, run this block in Bash with curl, GnuPG and GNU coreutils installed.
It verifies the signed checksums against the release key fingerprint, then installs the ZIP.
For another platform, select the matching archive from the release and verify it before installation.

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  trap 'rm -rf -- "${work:?}"' EXIT
  cd "$work"
  export GNUPGHOME="$work"
  base=https://github.com/pankolabs/terraform-provider-smtp2go/releases/download/v0.4.1
  archive=terraform-provider-smtp2go_0.4.1_linux_amd64.zip
  sums=terraform-provider-smtp2go_0.4.1_SHA256SUMS
  for file in "$archive" "$sums" "$sums.sig" provider-signing-key.asc; do
    curl -fsSL --retry 2 "$base/$file" -o "$file"
  done
  gpg --batch --import provider-signing-key.asc
  gpg --export B8A7C7F3D121193D1208D7D29FB491824EFB2913 > release.gpg
  gpgv --keyring "$work/release.gpg" "$sums.sig" "$sums"
  sha256sum --check --ignore-missing "$sums"
  dir="$HOME/.terraform.d/plugins/registry.terraform.io/pankolabs/smtp2go"
  mkdir -p "$dir"
  cp "$archive" "$dir/"
)
```

## First plan

In an empty directory, save this as `main.tf`. The plan reads the current key's permissions without changing the account. The Boolean output indicates whether the key explicitly grants domain reads. Wildcard grants are not expanded.

```hcl
terraform {
  required_providers {
    smtp2go = {
      source  = "registry.terraform.io/pankolabs/smtp2go"
      version = "0.4.1"
    }
  }
}

data "smtp2go_permissions" "current" {}

output "can_read_domains" {
  value = contains(data.smtp2go_permissions.current.endpoints, "/domain/view")
}
```

Run the following in Bash. The hidden prompt keeps the key out of shell history. In automation, inject `SMTP2GO_API_KEY` from your secret manager.

```bash
tofu init
tofu validate
read -rsp 'SMTP2GO API key: ' SMTP2GO_API_KEY
echo
export SMTP2GO_API_KEY
tofu plan
```

With this mirror, OpenTofu reports `unauthenticated` during installation because it calculates the package checksum locally. The earlier `gpgv` and `sha256sum` commands verify the release before installation. Stop if either command fails. Commit `.terraform.lock.hcl` with your configuration. A lock file generated this way initially covers only the platform you installed.

For Terraform, substitute `terraform` for `tofu`. Keep the explicit source hostname in both cases. If you use a custom CLI installation policy, include the mirror directory in that policy.

## Before the first apply

[Choose the right credential](docs/index.md) and grant only the endpoints the resource needs. Import existing objects before applying. Check the plan for unexpected creations, updates and deletions. Protect state, saved plans and backups even when the CLI hides sensitive values.

## API change alerts

On the first day of each month at 08:17 UTC, a GitHub-hosted runner compares
[SMTP2GO’s published API](https://developers.smtp2go.com/reference/general-api-resources)
with the [reviewed fingerprints](scripts/smtp2go.json). Git keeps the fingerprint history.
The check identifies affected paths but cannot recover old field definitions.
It uses no mail account credentials.
The check opens an issue for new, removed or changed paths, shared settings or
a failed schema download. A different alert triggers a comment on the open issue.
Close the issue after reviewing the changes.

Run `python3 scripts/check_api.py` to list affected paths. Review the upstream
definitions and update provider tests before running
`python3 scripts/check_api.py --refresh`. Commit the reviewed baseline.
The comparison ignores documentation and examples. It cannot detect undocumented
server behavior.

## Development

Run the provider and monitoring tests from the repository root. They use fixtures and need no credentials.

```sh
go test ./...
go vet ./...
python3 -B -m unittest discover -s scripts
bash scripts/test_notify.sh
```

Build the release archives with `sh release.sh 0.4.1` using Go 1.27.3, zip and GNU coreutils.

The tag workflow creates a draft. Verify the archives, sign the checksum file locally and attach the detached signature and public key before publishing.

Use example domains and synthetic API responses in issues and pull requests. Keep API keys, state files, plans and debug logs private.

This community provider is licensed under [MPL 2.0](LICENSE).
