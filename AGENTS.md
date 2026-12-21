# AGENTS.md

This file provides guidance to AI Agents working in this repository with basic context and guidelines needed for `terraform-provider-msgraph` development.

## Contributing

When contributing, follow the [developer guide](README.md#developing-the-provider) and the guidelines in:

- [Design Principles](contributing/design_principle.md)
- [Test Coverage](contributing/test_coverage.md)

### Code Additions

- Follow [Design Principles](contributing/design_principle.md) and the patterns in nearby resources, data sources, and tests. Keep each change focused on one problem.
- For changes to Terraform planning or state, check that existing configurations still work and that a second plan after apply shows no unexpected changes.
- For user-facing changes, update schema descriptions, templates, or examples as appropriate. Run `make docs` and include the [generated documentation](README.md#generating-documentation) rather than editing `docs/` directly.

## Tests

Follow [Test Coverage](contributing/test_coverage.md). Primary coverage is acceptance tests using real Terraform operations (`plan`, `apply`, `import`, etc.).

AI models often generate extensive unit tests for trivial changes; these will not be accepted (including tests for standard Terraform Framework/SDK behavior such as `ForceNew` replacement, or HTTP-mocked lifecycle tests). When adding a unit test for complex logic, describe the reasoning in a comment in the test file.

## Opening a pull request

Use the [pull request template](.github/pull_request_template.md).
