# smtp2go_api_key

Manage an individual SMTP2GO API key. The provider credential needs `/api_keys/view` and the corresponding `/api_keys/add`, `/api_keys/edit` or `/api_keys/remove` permission for each operation. SMTP2GO restricts new grants to permissions held by the provider credential. The resource refuses to manage that credential itself.

**The full child key is stored in state and may appear in saved plans.** The sensitive flag hides it from normal CLI output. Use encrypted storage and restrict access to state, backups and plans. Use [the read-only inventory](../data-sources/api_keys.md) if you cannot store credentials there.

```hcl
resource "smtp2go_api_key" "reader" {
  description = "Sender domain inventory"
  endpoints   = ["/domain/view"]
  status      = "allowed"

  lifecycle {
    prevent_destroy = true
  }
}
```

## Arguments

- `description` is a required nonempty label. Keep secrets out of this field.
- `endpoints` is a required set of allowed API paths. Use explicit paths to limit access.
- `status` is required. Choose `allowed`, `blocked` or `sandbox`.
- Set `custom_ratelimit_value` and `custom_ratelimit_period` together, for example `100` and `"1 day"`. Omitting both disables the custom limit.
- `open_tracking_enabled`, `click_tracking_enabled` and `feedback_enabled` default to false. Set them explicitly to match an existing key before import.

## Results

`api_key` is the sensitive child credential. `username` identifies the child. The provider records `manager_username` to distinguish a missing key from an account switch. Updates use PATCH and the provider reads back the settings. Destroy revokes the credential and checks the account inventory.

If creation times out, check the dashboard for a new key before retrying. SMTP2GO masks existing keys in the inventory API.

## Import

Supply the full child key in `SMTP2GO_IMPORT_KEY` through a secret manager. Pass only its 16-character username as the import ID. Keep the separate management credential in `SMTP2GO_API_KEY`.

```sh
tofu import smtp2go_api_key.reader "$CHILD_USERNAME"
unset SMTP2GO_IMPORT_KEY
tofu plan
```

Review all permission, tracking and limit changes before applying. Losing the credential can interrupt delivery for every client that uses it.
