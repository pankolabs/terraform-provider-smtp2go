# smtp2go_api_key_limit

Import a rate limit without storing the full key. Use the lowercase SHA-256 digest of the API username returned by `smtp2go_api_keys`. Hash the username exactly, without a trailing newline. The provider requires `/api_keys/view`.

```hcl
resource "smtp2go_api_key_limit" "mailer" {
  fingerprint = sha256("api-XXXXXXXXXXXX")
  value       = 100
  period      = "1 day"
}

import {
  to = smtp2go_api_key_limit.mailer
  id = sha256("api-XXXXXXXXXXXX")
}
```

Match the current limit before importing. Omit both fields for an uncapped key. To set or change a cap, grant the manager `/api_keys/edit` and supply the matching child credential in `SMTP2GO_IMPORT_KEY` at apply time. Apply one limit change at a time. The provider checks the fingerprint and current limit before sending a partial update.

Removing this resource leaves the key and its limit in place. You cannot remove a cap, create a key or revoke one through this resource. Avoid managing the same key with `smtp2go_api_key`.
