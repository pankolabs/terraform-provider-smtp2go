# smtp2go_smtp_users

Read SMTP user metadata through `/users/smtp/view`. The data source takes no arguments.

```hcl
data "smtp2go_smtp_users" "account" {}
```

The sensitive `users` map uses usernames as keys. Each entry includes `status`, `sending_allowed`, `custom_ratelimit`, `custom_ratelimit_value`, `custom_ratelimit_period`, `open_tracking_enabled`, `click_tracking_enabled`, `feedback_enabled` and `archive_enabled`. Optional fields are null when absent.

Protect saved plans and state because they contain usernames and sending settings. The provider excludes passwords, descriptions, message content and notification addresses.
