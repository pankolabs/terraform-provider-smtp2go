# smtp2go_smtp_user

Import an existing SMTP user by its exact username. The provider reads settings through `/users/smtp/view`. Imports start with updates and deletion disabled.

```hcl
resource "smtp2go_smtp_user" "mailer" {
  username = "mailer@example.com"
}
```

```sh
tofu import smtp2go_smtp_user.mailer mailer@example.com
```

## Configuration

- `username` is required and immutable. The provider marks it sensitive.
- `password_env` names a dedicated environment variable matching `SMTP2GO_SMTP_PASSWORD_[A-Z0-9_]+`. Set the variable in your runner through a secret manager. Only the variable name enters the configuration and state.
- `status` accepts `allowed`, `blocked` or `sandbox`. The API defaults new users to `allowed`.
- `open_tracking_enabled`, `click_tracking_enabled`, `feedback_enabled` and `archive_enabled` are optional booleans. Omitted settings follow the account.
- `allow_update` and `allow_destroy` default to false. Apply `allow_destroy = true` separately before removing the resource to permit `/users/smtp/remove`.

The provider reads `sending_allowed`, `custom_ratelimit`, `custom_ratelimit_value` and `custom_ratelimit_period` from SMTP2GO. It records the provider key's username in `manager_username`. After changing the provider key, verify the account and reimport the user.

## Creation and edits

Creation requires `/users/smtp/add` and a populated password variable. Start new users in sandbox mode if they should not deliver mail.

```hcl
resource "smtp2go_smtp_user" "trial" {
  username     = "trial@example.com"
  password_env = "SMTP2GO_SMTP_PASSWORD_TRIAL"
  status       = "sandbox"
}
```

SMTP2GO can generate a password when an edit leaves it blank. To change settings, set `allow_update = true` and provide the current password through `password_env`. The provider checks that the password matches the one returned by the API before calling `/users/smtp/edit`. **If the account hides passwords, edits are blocked.** Changing the environment variable alone never rotates the password.

If verification fails after a write, inspect the account before retrying. Import any successfully created user.
