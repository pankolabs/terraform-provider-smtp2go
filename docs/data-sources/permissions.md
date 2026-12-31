# smtp2go_permissions

Reads the current API key's permitted endpoints from `/api_keys/permissions`. Takes no arguments. The computed `endpoints` field is a set of strings.

```hcl
data "smtp2go_permissions" "current" {}

output "can_read_domains" {
  value = contains(data.smtp2go_permissions.current.endpoints, "/domain/view")
}
```

The example checks for an explicit endpoint. It does not expand wildcard grants.
