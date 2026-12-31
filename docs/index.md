# SMTP2GO provider

Set the environment variable `SMTP2GO_API_KEY` to an API key with sender domain permissions. The provider uses the global SMTP2GO API endpoint. It accepts no configuration arguments.

Register a [sender domain](resources/sender_domain.md), publish its two CNAMEs, then request [verification](resources/sender_domain_verification.md).

Inspect the current key with [smtp2go_permissions](data-sources/permissions.md). To audit all keys on an account, use [smtp2go_api_keys](data-sources/api_keys.md).

To create or update a credential, use [smtp2go_api_key](resources/api_key.md). This resource stores the child credential in state. Use the read-only inventory when state must exclude credentials.
