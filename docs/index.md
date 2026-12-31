# SMTP2GO provider

The provider uses the global SMTP2GO API at `https://api.smtp2go.com/v3/`. Start with the [installation and read-only plan](../README.md#installation). All examples assume the same `required_providers` block.

## Credentials

The optional Boolean `use_inventory_key` defaults to `false`. It selects which environment variable the provider reads. A missing or empty selected variable stops configuration.

| Setting | Environment variable |
| --- | --- |
| Default | `SMTP2GO_API_KEY` |
| `use_inventory_key = true` | `SMTP2GO_INVENTORY_KEY` |

For a separate reader, issue a key with only the required view permissions. The alias selects a credential. SMTP2GO enforces the permissions. For example, this lookup needs `/users/smtp/view`.

```hcl
provider "smtp2go" {
  alias             = "reader"
  use_inventory_key = true
}

data "smtp2go_smtp_users" "current" {
  provider = smtp2go.reader
}
```

Use the same account for plan and apply. For managed SMTP users, keep the same provider key across operations. The provider checks its username against state.

## Resources and imports

| Resource | Import ID | Effect of destroying the resource |
| --- | --- | --- |
| [smtp2go_sender_domain](resources/sender_domain.md) | Lowercase domain | Removes registration. Delivery can stop. |
| [smtp2go_sender_domain_verification](resources/sender_domain_verification.md) | Verified domain | Forgets the check. DNS and registration remain. |
| [smtp2go_api_key](resources/api_key.md) | Child API username | Revokes the child key. |
| [smtp2go_api_key_limit](resources/api_key_limit.md) | SHA-256 of the API username | Leaves the key and limit intact. Import only. |
| [smtp2go_smtp_user](resources/smtp_user.md) | Exact SMTP username | Refuses deletion unless previously enabled in state. |
| [smtp2go_webhook](resources/webhook.md) | Numeric webhook ID | Removes the webhook and stops notifications. |

**Keep credentials out of import IDs.** Full API key management stores the child key in state. To import it, supply the full key through `SMTP2GO_IMPORT_KEY`. For a limit-only resource, supply that variable only when applying a limit change. Do not manage the same key with both resources.

SMTP user creation reads a password from the environment variable named by `password_env`. Editing settings leaves the password untouched. State can contain usernames, webhook destinations and other operational details. Restrict access to state, plans and backups.

## Read-only data sources

| Data source | Result |
| --- | --- |
| [smtp2go_permissions](data-sources/permissions.md) | Endpoint grants for the selected key |
| [smtp2go_api_keys](data-sources/api_keys.md) | Key permissions, sending status, limits and tracking settings |
| [smtp2go_smtp_users](data-sources/smtp_users.md) | SMTP user status, limits and tracking settings |
| [smtp2go_webhooks](data-sources/webhooks.md) | Webhook IDs, formats and paused status |
| [smtp2go_account_inventory](data-sources/account_inventory.md) | Sender and recipient restrictions and counts for IPs, senders, templates and subaccounts |

The account summary cannot change restrictions, provision IPs or manage templates or subaccounts.
