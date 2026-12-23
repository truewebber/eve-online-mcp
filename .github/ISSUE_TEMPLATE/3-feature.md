---
name: Feature (ready to build)
about: A full specification with behaviour, code pointers and acceptance criteria. For contributors who know the codebase. If you have an idea, use "Feature request" instead.
labels: enhancement
---

<!--
This template is for an issue someone can build from its text alone.
Check it against "When an issue is ready to build" before submitting:
https://github.com/truewebber/eve-online-mcp/blob/master/CONTRIBUTING.md#when-an-issue-is-ready-to-build
Not sure about a section? Use "Feature request" and we will write the specification.
Examples: issues 5 to 9 in this repository. Delete these comments before submitting.
-->

**As a** <!-- who -->
**I want** <!-- what -->
**so that** <!-- why -->

<!-- One or two paragraphs: what changes and what stays as it is. Name the tool and its new parameters. -->

## Behaviour

<!--
Every rule the code has to follow, as a list or a table: defaults, limits, what is refused, what the result contains.
Give formulas and ids in full. Say which facts you checked, how and when, and which you did not.
-->

## Where

<!--
Files and functions to change, with paths from the repository root.
ESI endpoints used: already in docs/ESI.md, or new.
-->

## Acceptance criteria

```gherkin
Feature:

  Scenario:
    Given
    When
    Then
```

## Done when

- Every scenario above has a test. Tests run offline on recorded ESI fixtures (`internal/adapter/esi/http/testdata`); CI never calls CCP.
- `make ci` passes: lint, unit tests, store tests and `tests/`.
- [docs/TOOLS.md](https://github.com/truewebber/eve-online-mcp/blob/master/docs/TOOLS.md) describes the change in the same commit, and `make generate` refreshes `docs/docs.gen.go`. A new tool raises the tool count at the top of that file by one. Numeric bounds go in the Bounds column and in `patchBounds`, never in a description.
- A new ESI endpoint has its row in [docs/ESI.md](https://github.com/truewebber/eve-online-mcp/blob/master/docs/ESI.md) in the same commit.
- The code follows [docs/RULES.md](https://github.com/truewebber/eve-online-mcp/blob/master/docs/RULES.md).

Depends on: <!-- issue numbers, or delete this line -->
