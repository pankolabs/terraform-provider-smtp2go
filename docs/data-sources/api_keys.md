# smtp2go_api_keys

Reads account key metadata with `/api_keys/view`. Requires permission to view keys. Takes no arguments.

```hcl
data "smtp2go_api_keys" "account" {}

locals {
  senders_without_custom_limits = [
    for username, key in data.smtp2go_api_keys.account.keys : username
    if key.sending_status == "allowed" && key.custom_ratelimit != true
  ]
}
```

The computed `keys` map uses SMTP2GO usernames as identifiers. Each entry contains the following fields.

| Fields | Type |
| --- | --- |
| `status`, `sending_status` | String |
| `endpoints` | Set of permitted endpoint strings |
| `custom_ratelimit` | Boolean |
| `custom_ratelimit_value`, `custom_ratelimit_period` | Integer and string |
| `open_tracking_enabled`, `click_tracking_enabled`, `feedback_enabled` | Boolean |

Optional settings are null when omitted by SMTP2GO. An absent custom limit does not imply unlimited sending. Account limits still apply.

The map is sensitive. Terraform and OpenTofu can store usernames and permissions in state and saved plans. Protect these files and avoid printing them. The provider excludes API key values, descriptions, message text and notification addresses. This data source cannot create, edit or revoke keys.
