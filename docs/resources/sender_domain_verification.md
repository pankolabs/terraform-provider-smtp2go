# smtp2go_sender_domain_verification

Add this resource after publishing both CNAMEs. If Terraform manages your DNS, use `depends_on` to wait for both DNS resources.

```hcl
resource "smtp2go_sender_domain_verification" "mail" {
  domain = smtp2go_sender_domain.mail.domain
}
```

The required string `domain` identifies a registered sender domain. The provider asks SMTP2GO to verify it every 30 seconds for up to ten minutes. If DNS takes longer to propagate, run apply again.

If either verification flag clears, the next plan proposes verification again. Destroying this resource only forgets the check. It leaves DNS and the sender registration in place.

Grant `/domain/view` to read verification status and `/domain/verify` to request verification.

## Import

Import a domain after SMTP2GO has verified both records.

```sh
tofu import smtp2go_sender_domain_verification.mail example.com
```
