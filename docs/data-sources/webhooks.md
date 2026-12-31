# smtp2go_webhooks

Lists webhook status with `/webhook/view`. Takes no arguments.

```hcl
data "smtp2go_webhooks" "account" {}

locals {
  paused_hooks = [
    for id, hook in data.smtp2go_webhooks.account.hooks : id
    if hook.disabled
  ]
}
```

The computed `hooks` map uses webhook IDs as string keys. Each entry contains `disabled` (boolean) and `output_format` (`json` or `form`). The provider excludes URLs, authentication values, headers and usernames from inventory state.
