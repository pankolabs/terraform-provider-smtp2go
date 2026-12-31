# smtp2go_sender_domain

Registers a sender domain without automatic verification or a tracking certificate request.

```hcl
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

The required string `domain` is a lowercase domain name. Changing it replaces the registration. Destroying this resource removes the domain from SMTP2GO and can interrupt delivery. Use `prevent_destroy` on active domains.

| Computed attribute | Meaning |
| --- | --- |
| `dkim_name`, `dkim_value` | DKIM CNAME hostname and target |
| `return_path_name`, `return_path_value` | Return-path CNAME hostname and target |
| `verified` | True when both records were verified at the last refresh |

Grant `/domain/view` for refresh, `/domain/add` for registration and `/domain/remove` only if deletion is intended. After registration, publish both output entries as CNAMEs. The keys are hostnames and the values are targets. Add [verification](sender_domain_verification.md) once DNS resolves.

## Import

```sh
tofu import smtp2go_sender_domain.mail example.com
```
