---
applyTo: "**"
---

# MSGraph provider guidelines

## Making changes

- Follow the [design principles](../../contributing/design_principle.md), and the patterns in nearby resources, data sources, and tests. Keep each change focused on one problem.
- For changes to Terraform planning or state, check that existing configurations still work and that a second plan after apply shows no unexpected changes.
- Follow the [test coverage guidelines](../../contributing/test_coverage.md): prefer adding or extending acceptance tests for provider behavior changes, and add unit tests only for complex logic.

## Opening a pull request

Use the [pull request template](../pull_request_template.md). Keep the description under 2,000 characters when practical. Report what you tested and flag any checks you could not run.
