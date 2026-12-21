# Design Principle

- The MSGraph provider is a very thin layer over the Microsoft Graph REST APIs. It's used to authenticate to and manage MSGraph resources and functionality using the MSGraph APIs directly
- Prefer builtin Terraform features and constructs over implementing custom logic in the provider
