# smtp2go_webhook

Registers an HTTPS destination for SMTP2GO email or SMS events. New webhooks start receiving matching events immediately. Only use a destination you control.

```hcl
resource "smtp2go_webhook" "delivery" {
  url           = "https://example.com/events"
  events        = ["bounce", "delivered"]
  output_format = "json"
  usernames     = ["example-sender"]
}
```

## Arguments

| Name | Meaning |
| --- | --- |
| `url` | Required, sensitive. Use HTTPS with a lowercase DNS hostname. Exclude credentials, explicit ports, query strings and fragments. |
| `output_format` | Required. Use `json` or `form`. |
| `events` | Set of email event names such as `bounce`, `spam` or `delivered`. |
| `sms_events` | Set of SMS event names such as `delivered` or `failed`. |
| `headers` | Set of email header names to include in event payloads. Only include fields the receiver needs. |
| `usernames` | Required, sensitive set of sender usernames. Explicitly set `usernames = []` to include **all senders**. |
| `disabled` | Optional boolean. Set to `true` to pause an existing webhook. SMTP2GO creates webhooks enabled, so the provider rejects creation with `disabled = true`. |

Optional sets default to empty. Select at least one email or SMS event. SMTP2GO assigns the numeric `id`. The resource uses `/webhook/view`, `/webhook/add`, `/webhook/edit` and `/webhook/remove`.

SMTP2GO delivers the events. The provider checks URL syntax locally and never connects to the receiver. Verify that your hostname resolves to the intended public service. State and saved plans contain the full URL and usernames. Keep tokens out of paths and restrict access to these files.

## Import

Match the existing destination, events, headers and sender filters in configuration before applying changes. Use the numeric ID from SMTP2GO or [smtp2go_webhooks](../data-sources/webhooks.md).

```sh
tofu import smtp2go_webhook.delivery 1234
```

The resource refuses to manage webhooks with authentication settings, custom HTTP headers or unrecognized API fields. These settings can contain secrets or be lost during an edit. Leave those webhooks in place and use the inventory data source to check their status.
