# eve-mcp — Development Rules

**This document is normative.** These rules are not discussed. A PR, a
task file, a "for testability" comment, or a review note that disagrees
with this file is wrong. The product contracts live in
[PRD.md](PRD.md), [SPEC.md](SPEC.md), [TOOLS.md](TOOLS.md),
[ESI.md](ESI.md), [AUTH.md](AUTH.md) and [DB.md](DB.md). This file owns
how the code that implements them is written.

The sections below are the first unbreakable rules. Later sections may
be added; none of these is weakened by that.

## 1. Time is not a test seam

Production types do not carry a clock.

`time.Now` belongs in one of two places:

1. **Inside the function that needs "now".** The implementation reads
   the clock at the moment it runs. That call is a local detail of the
   function — not a field, not a constructor argument, not an interface.
2. **As a function argument that is part of the business question.**
   "Count mail since `since`", "is this session live at `at`", "expire
   everything before `cutoff`". The instant is domain input. It is not
   a hook so a test can pretend it is Tuesday.

**Forbidden** — these are the same crime:

- `now func() time.Time` on a struct
- a `Clock` interface, `NowFunc`, `timeNow` field, `WithClock` option
- storing `time.Now` (the function) so a test can overwrite it
- threading "current time" through constructors, options, or context
  *so that tests can stub it*

A `time.Time` **value** on a struct is data (`ExpiresAt`, `CreatedAt`,
`valid_til`). That is not a clock. Defaulting a zero `CreatedAt` to
`time.Now()` *inside the write* is form (1) and is fine.

**Tests do not receive a clock.** Time-dependent and concurrent
behaviour is tested with
[`testing/synctest`](https://pkg.go.dev/testing/synctest).
`synctest.Test` runs the real code in a bubble whose `time.Now`,
`time.Sleep` and timers are virtual; `synctest.Wait` (or
`synctest.Sleep`) waits until the bubble is durably blocked. The
production function still calls `time.Now()` itself.

When the instant is domain input, the test passes a `time.Time`. That
is exercising the API, not stubbing a clock.

A store test may persist a past timestamp
(`UPDATE … SET created_at = now() - interval '10 minutes'`) and then
run the real path. The clock is still Postgres `now()`, not a field on
`Store`. Do not wrap a test that talks to a real database or a real
network in `synctest.Test`: I/O outside the bubble is not durably
blocking and the bubble deadlocks.

## 2. Postgres constraints are not control flow

Write SQL that does not lose. Do not catch a unique, check, foreign-key
or exclusion violation and translate it into a business error.

The statement itself handles the race: `ON CONFLICT DO UPDATE`,
`ON CONFLICT DO NOTHING`, a `WHERE` on the conflict target,
`INSERT … SELECT`, `FOR UPDATE`, an advisory lock. A constraint that
still fires is a bug in the statement or the schema, and the error
propagates.

`RowsAffected() == 0` after a predicated `UPDATE` or
`INSERT … ON CONFLICT … WHERE` is a result, not a violation — that is
how ownership refuse works today and it stays.

**Forbidden:** branching on `pgconn.PgError`,
`pgerrcode.UniqueViolation`, `23505`, `23503`, `23514`, or any other
constraint SQLSTATE as if it meant "already exists", "owned by someone
else", or "token reused".

## 3. The linter is the style

[`golangci-lint`](https://golangci-lint.run/) as configured in
`.golangci.yml` is how this repository is written. `make lint` is the
contract. You obey it.

A lint finding is fixed by changing the code. `make lint-fix` is the
first move; read the diff.

`//nolint` is allowed only when, at this exact site, the linter is
wrong and rewriting the code would make it worse. The directive names
the linter and the reason on the same line. It is not a way to keep a
shape you like. Do not disable a linter in `.golangci.yml` to silence
one call site.

## 4. A failing test is a diagnosis

A red test has exactly two possible causes: the test is wrong, or the
business logic is. Find which, then fix that one.

- The test encodes a business case the product still promises, and the
  code disagrees → fix the code.
- The test asserts something the product does not promise, or the
  contract changed with the code → fix the test.

**Tests are deleted only when they do not help verify business logic**
— a duplicate of another case, an assertion about an implementation
detail that is not a product promise, or coverage of a behaviour that
was removed. A failing test is never deleted to go green.

## 5. Tests are the only proof the code works

Reading the code, running the binary once, and "it looks right" are not
feedback. A test that exercises the business case is.

Every new piece of business behaviour lands with tests for the cases
that matter: the happy path, the refuse, the expiry, the cap, the
ownership, the one-time consume — whatever the change claims. A change
that cannot be shown to work by a test has not landed.

A test runs on answers somebody wrote down. A request to a remote
service that has no recording, and no answer the test states, fails
the test. A fake does not invent one.

Where an answer comes from depends on what it is. The public world is
recorded from the live service. A character's own data is written by
hand as a scenario: a test needs a pilot whose story it knows, and a
living character's data is private and changes. An error is written
by hand from its documented shape. The fixture says which of these it
is, and a recording whose status is not the expected one is not
written.

## 6. The code is the documentation

Names, types, control flow and tests say what we meant. If a reader
cannot see it on the first pass, the code is wrong — rewrite it until
they can. A comment that narrates the next line, restates a name, or
apologises for a tangle is not documentation; it is the tangle staying.

A comment is allowed only in a rare, exceptional place, and only when
it keeps a business rule obvious without forcing the code into a worse
shape. It explains *why this rule is this shape*, never *what the next
statement does*. If the comment is doing the work the names should do,
delete the comment and rename.

The test for a comment: it states a fact from outside the code that
names, types and tests cannot show. Why a cache expires, where a
recorded number came from, how CCP answered on a given day. Anything
else is deleted or becomes a name.

## 7. Only gopkg/log writes to stdout and stderr

[`github.com/truewebber/gopkg/log`](https://github.com/truewebber/gopkg)
is the only writer to the process stdout and stderr. Help, fatals,
CLI reports, debug prints — if it would appear on std, it goes through
`log.Logger`. An HTTP response or a file is not std.

The logger is a **dependency**, and nothing else. `main` constructs it
(`log.NewLogger()`), `Close`s it on shutdown, and passes `log.Logger`
in. A type that logs has that field, set at construction. Nobody else
creates a logger, looks one up, or pulls one from context.

## 8. URLs are assembled, never concatenated

A host, a path, a query, a fragment — none of them is glued with `+`
or `fmt.Sprintf`. The string form of a URL is the output of
`url.URL`, `url.Values`, `url.JoinPath` / `path.Join`, and
`net.JoinHostPort`. That is what keeps `../`, a second host, or an
unescaped value out of the request — the same class of bug as SSRF,
open redirects, XSS in a `Location`, and an IDOR that is just an id
spliced into a path.

Only the host is configured, and it is a dependency. Endpoints are
constants in the code. Parsing a base URL and `JoinPath` on every
call is assembling a host that was already injected — keep `url.URL`
(or the host) on the client, set `Path` and `RawQuery` from the
hardcoded endpoint. `filepath.Join` is for files.

## 9. The user sees only static errors

The transport is the only place an error becomes a response. It logs
the internal error and returns a static message (and kind) from a
fixed catalog. Inner layers return real Go errors so the log can say
what broke; those strings never cross the edge — not in JSON, not in
HTML, not in a `Location`.

Validation may name the field that failed. The field name and the
invariant are still static (`character_id` / `must be a positive
integer`), not `err.Error()` from a parser or the database. If a case
has no catalog entry, the user gets the generic static error and the
real one stays in the log.

## 10. A function returns one result

A function or method returns one value, or two when the second is
`error` or `bool`. That second slot is the control channel — failed,
or not found / not present — not another piece of the answer. Two
business values are one result that has not been named yet: put them
in a struct.

A signature we do not own (generated code, an SDK callback) is not
this rule.

## 11. Domain and adapter are an entity and its contract

A `domain` or `adapter` package is first an entity (the type) and the
way to talk to it (the interface). The implementation of that
interface lives in a nested package — `pgx`, `http`, `api`. Examples:
`domain/user` and `domain/user/pgx`; `adapter/esi` and
`adapter/esi/http`.

The difference is ownership. **Domain** is an entity we own. **Adapter**
is an entity we do not — CCP, a vendor, a wire we did not invent.
Each domain has its own contract and its own repository. Nobody
implements someone else's repository.

A domain may hold another domain's type. A domain does not call a
repository, its own or a neighbor's. A repository does not call
another repository. When logic needs two domains, either they become
one domain with one repository, or the logic lives in a usecase that
takes both repositories.

Postgres is not an entity. It is how a domain repository is
implemented (`domain/user/pgx`). A package named `store` that talks
to every table is every domain's repository glued together — that is
not an adapter. ESI and SSO are adapters; the database is not.

**A type does not leave its layer.** Everything a `usecase` or
`service` package exports is written in that package's own types:
function parameters, results, and the fields of exported structs.

- `func (s *Session) Character(ctx) (*Character, error)` is right.
- `func (s *Session) Character(ctx) (*sso.CharacterToken, error)` is a
  leak: whoever calls it now depends on the SSO adapter.

To pass data up, copy it into your own type.

**Inside the package there is no such limit.** A usecase calls its
repositories and clients and works with the types they return. A
service does the same with its transport: an HTTP service works with
`net/http` and the generated OpenAPI types, a gRPC service would work
with its `pb` files. Those libraries are the service's dependencies,
as repositories are a usecase's.

**A package keeps its dependencies to itself.** It takes them in its
constructor, and the constructor names their contracts: that is
normal. It holds them in unexported fields. Nobody takes them from it.

**A stable type travels across layers.** The standard library is
stable by default: `int`, `string`, `time.Time`. We may declare our
own. A type is stable because we agreed it is, and a stable type is
not a domain.

An illustration, not a contract: no such type exists and none is
agreed. Imagine an `IPAddress` in `gopkg` with its own way to store
and print an address. Once we call it stable, it travels across
layers the way `time.Time` does.

## 12. SQL is declared

Every query is a `const`: plain SQL or a query template. `Exec`,
`Query` and `QueryRow` receive that name. A string literal at the
call is not a query; it is an undeclared one.

A migration file is already a declared query. `$1` is a parameter,
not concatenation.

## 13. Mocks are generated

A test double is `mockgen` output (`go.uber.org/mock`) by default,
driven by `go:generate` — ours or a dependency's. We write our own
only when a generated mock cannot do the job. Less code of our own is
fewer bugs. A handwritten `Silent`, `memFoo` or stub that a generated
mock replaces is a mock typed by hand; delete it and generate.
`internal/logtest` is that anti-pattern.

Keep generated mocks in one package where that is the natural home,
so tests import fewer packages and `go test` builds less. A real
Postgres, `httptest` or `synctest` is not a mock.

## 14. The application does not migrate

Schema migrations are an operator step or CI/CD, never a path inside
the running server. `Open` connects; it does not apply SQL. A pod
that migrates on boot is a migrator wearing a server binary.

Every migration file lives in `sql/` at the repository root. There is
no `Down`. We do not believe a migration can be rolled back. If the
binary talks to more than one database, `sql/` splits by database
(`sql/postgres/`, `sql/…`). Applying them is `goose`, a Makefile
target, a pipeline job, or a pair of hands.

## 15. One function, one job

Every function and method — exported or not — does one thing. That is
the Go way: short, obvious, not clever. A function that fetches,
decides, formats and writes is four functions that have not been
named yet.

Complicated business logic is those simpler functions called in
order, not a longer body. If the name needs "and", split it.

"One job" cannot be measured; length can. The linter stops a function
at 40 lines (`funlen`). A function under the limit can still do two
jobs: the limit is the part of this rule a machine holds, not the
rule.

## 16. Config is env on the binary

Config lives in `package main` (SPEC §2). It is env, and only env.
`main` reads the environment; what goes inward is already parsed.

Tests have no `main`. A test helper reads the environment when the
value changes between machines, in one place. An unset value is a
skip or an error that says so, never a default.

An env var exists only when the value changes between environments.
Timeouts, pool sizes, retry counts and the rest of "how this client
behaves" are constants in the adapter or domain that owns them.

A database is a connection string. A listener is host and port. Do
not name an env `ENDPOINT` or `ADDRESS`. An address is scheme, host,
port, path — each a field, combined in the name when they travel
together (`EVE_API_HOST`, `API_HOST_PORT`).

## 17. Nothing is filled in for you

A dependency that is not passed is a failed start, not a default
and not a no-op. Every field a type uses is set at construction.
The composition root names every one. Omitting one is not allowed.

An env var has no fallback. Absent or empty is a load error. The
example file shows what to set; the binary does not invent
loopback, a timeout, or a name. A value that does not change
between environments is not an env — it is a constant (rule 16).

A constructor does not repair a missing argument. `if dep == nil
{ dep = DefaultX() }` and `if timeout == 0 { timeout = 30s }`
are the same lie. The constructor checks, then returns an error
or the complete object. That is the only place a dependency is
tested for presence. After `New` / `Open`, it is there.

**Forbidden** in a usecase, a parent repository, an adapter, or
any method they expose:

- `if dep == nil { return }`
- `if dep == nil { return nil, err }` as a substitute for
  construction
- treating logger, metrics, a store, a client, or a lock as
  optional because "tests are easier" or "this path does not
  need it"

A silent implementation is a type you construct and pass. It is
not `nil`, and it is not a branch inside the callee. A test
passes every dependency the production constructor demands.

This rule is not `if err == nil`, not a domain miss
(`tok == nil` → not found), and not a tool argument whose
default lives in SPEC (`limit`, `concise`). Those are data.
A dependency is not data.
