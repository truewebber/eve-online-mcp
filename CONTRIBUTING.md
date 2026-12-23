# Contributing

Security problems are reported privately, see [SECURITY.md](SECURITY.md). Everything else starts with an issue.

## Which issue to open

| You have | Open | What happens next |
|---|---|---|
| a tool that answers wrongly or fails | **Bug report** | we reproduce it and rewrite it as a ready issue |
| an idea | **Feature request** | we decide whether it fits and write the specification |
| a full specification | **Feature (ready to build)** | it is checked against the list below |

Not sure whether your text is a full specification? Open a feature request.

An issue opened by anyone but the repository owner gets the `needs triage` label automatically (`.github/workflows/triage.yml`). The label comes off when the issue is ready to build or is declined.

An issue is one piece of work that one pull request can close. Work too large for that is an epic: an issue that lists its parts and is split into separate issues when work starts, like [issue 12](https://github.com/truewebber/eve-online-mcp/issues/12).

## When an issue is ready to build

It is ready when someone who knows the codebase, and nothing about the discussion behind the issue, can build it from the text alone. Check every point before you call it ready.

**The text stands on its own**

- [ ] Every term and rule is defined in this issue. If another issue defines it, repeat the rule here and name that issue. "Orders that count at the station" is a rule; [issue 6](https://github.com/truewebber/eve-online-mcp/issues/6) spells it out as a table.
- [ ] Formulas, ids and constants are written out in full. For each fact, the issue says where it comes from and when it was checked, or says plainly that it was not checked. [Issue 7](https://github.com/truewebber/eve-online-mcp/issues/7) has a section for this.
- [ ] The issue says what is out of scope.
- [ ] `Depends on:` lists the issues that must land first.

**The behaviour is complete**

- [ ] Parameters are in a table: type, required or not, bounds, default.
- [ ] Combinations are decided: what happens when two parameters disagree, when both of two alternatives are given, and when neither is.
- [ ] The fields of the result are listed, with what each means.
- [ ] Refusals and errors are listed: an unknown name, an empty result, no access.
- [ ] The cost of one call is stated: how many ESI requests at most, and what happens at the limit. The limits are in [docs/SPEC.md](docs/SPEC.md) §5.

**It fits the code as it is today**

- [ ] "Where" names the files and functions to change, with paths from the repository root.
- [ ] ESI endpoints are named, and each is marked as already in [docs/ESI.md](docs/ESI.md) or new. Check that a new one exists at the compatibility date the server pins.
- [ ] If a rule in the code or in `docs/` stands in the way, the issue says so and gives the design. [Issue 11](https://github.com/truewebber/eve-online-mcp/issues/11) has "What stands in the way today" and "Design" for that.
- [ ] The documents that change with the code are listed.

**The scenarios can be tested**

- [ ] Every rule above has a scenario, and every scenario checks something a rule states.
- [ ] Scenarios use concrete inputs and expected numbers: "sales_tax_isk is 420000.00", not "the tax is computed from the skills". Do the arithmetic and check it.
- [ ] Every scenario can happen in today's code. A connection never holds fewer scopes than the build requires ([docs/SPEC.md](docs/SPEC.md) §3.2 and §3.5), so "a scope is missing" is not a scenario.
- [ ] "Done when" is filled in. The template has the standard lines; add what is specific, for example a manual check before release.

## From a bug report to a ready issue

A bug report says what the reporter saw. Before work starts, it is rewritten in this order, as in issues [2](https://github.com/truewebber/eve-online-mcp/issues/2), [3](https://github.com/truewebber/eve-online-mcp/issues/3) and [4](https://github.com/truewebber/eve-online-mcp/issues/4):

1. What is wrong, with the evidence: the call, the answer, the date, and the cause if it is known.
2. **Expected:** one sentence.
3. `## Behaviour`, `## Where`, `## Acceptance criteria` and `## Done when`, by the same checklist as a feature. One scenario reproduces the bug; another shows that what worked before still works.

## Creating issues from the command line

`gh issue create --body-file` does not apply a template. Take the sections from [.github/ISSUE_TEMPLATE/3-feature.md](.github/ISSUE_TEMPLATE/3-feature.md) and set the label yourself: `bug` or `enhancement`.

## Code

[docs/RULES.md](docs/RULES.md) says how the code is written, and it is not up for discussion in a pull request. The other documents in `docs/` are normative too: a behaviour change lands in the same commit as its document. Run `make ci` before you push. The commands are in the [README](README.md#developers).
