# Annals

This repository is public and estate-neutral. Every name in a test, an
example, or a doc comes from the fixture world:
https://github.com/orchard-suite/hedge/blob/main/docs/fixtures.md.

Annals: one record of what every actor (person, agent, or system)
did across every product. Products post events to it; people read the board; agents ask it
over MCP. Read `README.md` and `docs/event.md` first.

## Shape

- `cmd/annalsd` is the server. One Go module, one static binary, no cgo.
- `docs/event.md` is the event contract in words and `schema/event.json`
  is it as JSON Schema. Its Go form is the `annals` package of
  `github.com/orchard-suite/platformkit/v3`, which this server validates with and
  products post with. The three change together;
  `internal/contract/contract_test.go` checks the schema and the Go
  validator agree on every example in `schema/examples/`.
- `internal/store` is ClickHouse (`clickhouse-go`, native protocol):
  records as append-only rows in `records` with the full JSON beside the
  indexed columns, sender tokens as hashes in `tokens`, and the key that
  makes people refs in `settings`. `proof` counts what the watch saw per
  effect kind, blueprint, path, and sender, filled by the materialized
  view `proof_feed_stated` from each `change.observed` record of a stated
  change (one with an `after_hash`; a verdict on an unstated change earns
  no proof), so a proof read
  never scans records. A schema change only adds: a column by `ALTER ...
  ADD COLUMN`, never a rewrite. ClickHouse has no unique keys, so the
  store keeps "one record per source and event_key" itself: it is the only
  writer, claims each key in memory while writing it, and looks it up
  first. Tests run on a real ClickHouse that `make check` starts in Docker
  (`internal/store/storetest`).
- `internal/gate` scores the change gate from the change events, by week:
  per effect family the needless asks, misses, unknowns, and wait with
  their coverage, and per draft pack its asks to no one and their harm. It
  knows the estate's own effect kinds from the estate's gate pack
  (`GATE_PACK`, read by `ReadSettings` with the platform kit's
  `change.PackKinds`), so the pack stays the one place they are named. It
  is pure: the store hands it the records (`Store.Changes`), and
  `internal/server/gate.go` answers it as tables on `/v1/gate/families`
  and `/v1/gate/drafts`. A change nobody stated (a `change.written`
  record with no cause, ORC-6006) is never in those numbers: `unstated.go`
  counts it apart, by week and log, by thing, or by actor, with what the
  watch saw of it, on `/v1/gate/unstated`, its actors shown at the
  token's level. A person's yes is never one of its labels; only a
  sight's verdict and a joined incident are.
- `internal/people` decides what a caller sees of people: a reader sees
  each person as a ref, a PII reader and an admin see the person. Every
  read on both ports goes through it, and a reader's filters match refs
  only. Its `Directory` matches every id a person was posted under to
  one person (their Entra object id), at read time: records keep the ids
  they were posted with, the `*_ref` columns hold each id's own filed
  ref, and a read turns them into the person's shown ref. The store keeps
  the directory in `people` and `identities`.
- `internal/directory` fills the directory from the tenant's Entra users
  (Graph's user delta query) when the pod signs in by workload identity.
  `internal/graph` is the Graph client it and the collector share.
- `internal/server` answers on two ports, one per kind of caller:
  - `API` (8081): `/v1/events`, `/v1/stats`, `/v1/proof`, `/v1/gate/*`, `/mcp`, `/healthz`. Trusts
    only a bearer token Annals issued; `/healthz` is open.
  - `Session` (8080): the board and token administration. Trusts the front
    door's `X-Forwarded-Email` and `X-Forwarded-Groups`; only Traefik may
    reach it. The kit's `door` gates each route. The door strips the
    `annals.` prefix from the Entra roles, so `Reader` opens the board,
    `PiiReader` also shows people, and `Admin` adds the tokens; a prefixed
    role stops the server at start.
- `orrery.yaml` says what this repository builds: the service, its APIs,
  and its logo, `logo.svg`. Muster reads it from the repository and
  writes it to Orrery; the app never describes itself.
- `openapi.yaml` is the API port's REST routes as OpenAPI 3.1, named by
  `spec` in `orrery.yaml`. A route added to or removed from
  `internal/server/apiport.go` changes it in the same commit;
  `internal/server/openapi_test.go` fails while the two differ.
- `internal/annalsmcp` is the MCP server (official Go SDK, streamable HTTP,
  stateless) with `annals_search`, `annals_actor_summary`, and
  `annals_target_history`.
- `internal/retention` deletes records by age per source, hourly.
- `internal/selfaudit` writes Annals' own records under source
  `annals` (`token.issue`, `token.revoke`, `token.watches`, `people.view`,
  `people.link`, `people.unlink`, `retention.prune`), validated like
  any event and put straight into the
  store. A write never blocks or fails the action it records: it runs on
  its own goroutine, and a failure is logged and counted in
  `annals.self.records`. A new self record goes through it, and the
  README's "Annals' own records" lists it.
- `cmd/annals-m365` and `internal/m365` are the Microsoft 365 collector,
  in the same image: Graph's audit log query API, signed in with a
  federated workload token, mapped to events and posted in batches. It is
  a sender like any product; it holds an Annals token and nothing more.
  `docs/adapters/m365.md` is its contract.
- The kit's `telemetry` sets up JSON logs, OTLP, `annals.build_info`, and
  the process metrics, and its `faro` relays the board's browser
  telemetry. `internal/metrics` is Annals' own metrics, the ones an
  estate's dashboards and alerts read. Their names are a contract: rename
  one only as a breaking change, and say so in the commit.
- `docs/adapters/` is how each product posts.

## Rules

- A record names who did what, to what, with whom; never content or a
  secret. People go only in person fields, which every read masks by the
  caller's level; never add a read path that skips `internal/people`. Keep
  the validator strict: a new field is a contract change and lands in all
  three forms of the contract plus an example.
- Records are append-only. The only delete is retention. A correction is a
  new record with `corrects`.
- Never let a header set identity on the API port, never accept a bearer
  token on the session port, and never add a route that skips either check.
- Every change on the session port checks `Origin` against `PUBLIC_URL`.
- A token's secret is shown once and only its hash is stored. A token posts
  as one `source` and reads at one level, `reader` or `pii`. Tokens never
  administer. Only a token an admin lets watch (`watches`) posts
  `change.observed`, which counts as proof. Whoever changes a token that
  exists holds `tokWrite` from reading it on.
- Both ports are `guard.Port`s: a route is shut to a stranger until its
  pattern is on the port's public list with a reason, and `shut_test.go`
  walks every route. `cmd/annalsd` wraps each in the telemetry handler.
- Logs are JSON lines on stdout with `trace_id`. Log both branches of every
  decision about who is let in and every refused event with its reason.
- Metric attributes are low-cardinality: a source, an outcome, a reason.
  Never an actor, a target, or a key.
- No continuously repainting CSS animations. The board is phone-first and
  works in light and dark.
- No em dashes or en dashes in prose. No real names or emails in fixtures
  or docs.
- The top third of a page shows what the page is for (Orchard decision
  4030): a title, a line of facts, and a line of controls at most sit
  above it, and an alert is one line. `internal/server/page-tops.json` lists every
  page, what it is for, and where that starts, and `TestPageTops` fails
  when a change adds to a page's top or draws a page that is not listed.
  Put the addition below, in a menu, or on a line already there. A new
  page gets its `path`, `for`, and `at`, then
  `PAGE_TOPS=write go test ./internal/server -run TestPageTops`. Never raise a
  count by hand. A page over the limit names what will fix it in `owed`.

## Delivery

Agents push to main.

Commit on `main` with conventional commits and land with `make land`
(`make land BRANCH=<branch>` from a worktree). `release-damnit land` runs
the config's check, `make check`, on the tree that lands and signs a landing
proof the release verifies. CI runs the same check (`.github/workflows/test.yml`)
on every pull request and before every release, then versions every `feat`
and `fix`, tags it, and builds and signs
`ghcr.io/orchard-suite/annals:<version>` for `linux/amd64`. Never edit
`VERSION`, the manifest, or `CHANGELOG.md` by hand.

Last, the release moves the branch `released` to its commit, fast-forward
only, once everything it publishes is signed (`released.yml`). An estate
deploys the version `VERSION` names at that branch.

## Checks

```bash
make check
```

Run it before every commit; `make land` runs it again and signs its proof. It
needs Docker and Go (see `go.mod`).
