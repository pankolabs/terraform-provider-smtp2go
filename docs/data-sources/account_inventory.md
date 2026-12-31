# smtp2go_account_inventory

```hcl
data "smtp2go_account_inventory" "current" {}
```

This read-only summary omits addresses, IPs, template content and subaccount identifiers. It returns the sender restriction mode (`sender_mode`), recipient restriction flag (`recipients_enabled`) and these counts.

| Attribute | Required permission |
| --- | --- |
| allowed_senders | /allowed_senders/view |
| allowed_recipients | /allowed_recipients/view |
| ip_auth | /ip_auth/view |
| ip_pools | /dedicated_ips/view |
| single_senders | /single_sender_emails/view |
| templates | /template/search |
| subaccounts | /subaccounts/search |

All seven permissions are required. Search counts use the total across pages.
