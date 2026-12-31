# smtp2go_sender_domain

Registers a sender domain without automatic verification or a tracking certificate request.

```hcl
resource "smtp2go_sender_domain" "mail" {
  domain = "example.com"
}
```

The required string `domain` is a lowercase domain name. Changing it replaces the registration. Destroying this resource removes the domain from SMTP2GO and can interrupt delivery. Use `prevent_destroy` on active domains.

| Computed attribute | Meaning |
| --- | --- |
| `dkim_name`, `dkim_value` | DKIM CNAME hostname and target |
| `return_path_name`, `return_path_value` | Return-path CNAME hostname and target |
| `verified` | True when both records were verified at the last refresh |

## Import

```sh
terraform import smtp2go_sender_domain.mail example.com
```
