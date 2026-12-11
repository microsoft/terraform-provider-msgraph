# MSGraph update resource can be imported using the resource item URL, e.g.
terraform import msgraph_update_resource.application_update applications/00000000-0000-0000-0000-000000000000

# For resources that use the beta API, append ?api-version=beta to the import ID:
terraform import msgraph_update_resource.application_update 'applications/00000000-0000-0000-0000-000000000000?api-version=beta'

# In Terraform 1.12+, MSGraph update resource can also be imported using an import block with identity:
import {
  to = msgraph_update_resource.application_update
  identity = {
    url         = "applications/00000000-0000-0000-0000-000000000000"
    api_version = "v1.0" # optional, defaults to "v1.0"
    body = jsonencode({
      displayName = null
    }) # optional, JSON-encoded object of properties to import into body
  }
}
