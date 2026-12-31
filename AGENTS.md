# Pravara Mes Agent Operating Guide

> [!IMPORTANT]
> MADFAM-ENCLII-FIRST-LEGACY-RAW v1: This document contains legacy raw infrastructure command examples.
> Routine production operations must use Enclii web, API, or CLI. Treat raw
> `kubectl`, `helm`, SSH, provider CLI/API, `docker exec`, and direct container
> access as platform bootstrap or documented break-glass only, and record any
> missing Enclii adapter gap.


<!-- MADFAM-AGENTS-CANONICAL v1 -->

This is the canonical instruction file for Claude, Codex, and any other LLM
agent working in this repository. `CLAUDE.md` is kept only as a compatibility
redirect and should not become the source of truth again.

## Required operating doctrine

- Read this file before making repo changes.
- Prefer existing repo conventions, scripts, and docs over introducing new
  patterns.
- Preserve user work and never revert unrelated changes.
- Treat production operations as Enclii-first: use Enclii web, API, or CLI for
  provisioning, deployment, observability, domains, secrets, provider
  operations, scaling, rollback, and remediation.
- Use direct `kubectl`, `helm`, SSH, provider CLIs/APIs, `docker exec`, or
  direct container access only for platform bootstrap or documented break-glass
  emergencies when Enclii is unavailable or lacks an implemented adapter.
- Record any missing Enclii adapter gap instead of normalizing raw production
  access in docs or runbooks.
- Treat this repository as physical-operations software. Do not run commands,
  scripts, tests, migrations, or adapters that can move machines, dispatch jobs,
  open network access to fabrication equipment, or change machine credentials
  unless the user explicitly asks and the command is scoped to simulator,
  dry-run, or a named safe environment.
- Keep environment examples placeholder-only. Do not add live credentials,
  token-shaped examples, machine connection strings, base64-encoded secrets, or
  production webhook URLs to docs, templates, workflow logs, issues, PRs, or
  LLM chat.

## Repo entrypoints

- `README.md`
- `ECOSYSTEM.md`
- `docs/`
- `infra/`
- `.github/workflows/`

## LLM context files

- `llms.txt` is the compact context index.
- `llms-full.txt` is the durable full-context map and operating contract.
- `AGENTS.md` is canonical for agent instructions.
- `CLAUDE.md` redirects here for Claude compatibility.

## Maintenance

Regenerate or repair these files with
`internal-devops/scripts/sync-agent-docs.py` from the labspace ecosystem.

## Repo facts (verified against `main`, 2026-10-02)

- **What deploys.** Merging to `main` is the deploy.
  `.github/workflows/build-deploy.yml` (path-filtered) builds pravara-api,
  telemetry-worker, pravara-ui, pravara-landing and pravara-gateway;
  `.github/workflows/deploy-admin.yml` builds pravara-admin (`apps/admin`).
  Both sign with cosign and commit digests to
  `infra/k8s/production/kustomization.yaml`, which Argo CD auto-syncs.
  `**.md` and `docs/**` changes trigger no build. **Migrations are not
  applied by the deploy**: an operator applies them before the merge whose
  code needs them (`docs/operations/applying-migrations.md`). visualization-engine,
  video-streaming, ml-orchestrator, luban-bridge, octoprint-connector and
  machine-adapter are **not built or deployed** by any workflow. See
  README.md «Deployment». machine-adapter runs on site boxes as the
  Sparkplug B edge node (`deploy/edge/`, `packages/sparkplug/`).
  telemetry-worker runs the Sparkplug primary host when
  `PRAVARA_SPARKPLUG_ENABLED` is set; pravara-api serves the broker's
  HTTP auth/ACL on an internal port and edge enrollment
  (`docs/operations/sparkplug-broker-and-enrollment.md`).
- **Toolchains.** Go `go 1.25.0` with toolchain `go1.25.14` (`go.work`, each
  `go.mod`, the builder images and `GO_VERSION` in the workflows move
  together). Node 22 in CI. pravara-ui and pravara-landing use Next 15.5;
  admin uses Next 16.3, where `next lint` no longer exists.
- **Tests and gates.** CI gates the six `go.work` modules (vet, race tests,
  golangci-lint, gofmt), pravara-ui (lint, typecheck, build; its tests are
  `continue-on-error`) and pravara-landing (lint, typecheck, tests, build).
  admin, luban-bridge, octoprint-connector and ml-orchestrator suites run
  only locally. Commands are in README.md «Testing». Known red suites are
  in the roadmap's pending list.
- **Not in `go.work`.** apps/video-streaming does not build (pion API
  drift). Do not add it to `go.work` until it does.
- **Cross-repo contracts.** README.md «Related repositories / contracts»
  lists each contract with the doc on the other side. Cotiza → Pravara order
  intake is held by a shared file,
  `docs/contracts/cotiza-order-intake.v1.json` (owner ruling: Cotiza adopts
  this webhook with its Janua machine client); Cotiza keeps a verbatim copy,
  so change both copies together. The Pravara → PhyndCRM signature header has
  drifted: do not "fix" one side without the owner's decision on which side
  is canonical.
- **Native MCP.** `POST /mcp` on the API host (RFC 0051), for agents
  reading the cost ledger's inputs: read tools `mes_job_consumption`,
  `mes_inventory_levels` and `mes_count_totals` (the last physical count's
  date and totals), quantities only, no write tools. Janua machine
  tokens (`client_credentials`, audience `pravara-api`, org-bound) with
  scope `pravara-cogs:read`; tenant from the token, as on HTTP. Off unless
  `PRAVARA_MCP_ENABLED=true`, and **only the owner turns it on**: agents
  never set it. Keep `MCPCoverage()` (`internal/api/mcp_routes.go`) current:
  a new route under jobs, inventory, dispatch or machine control fails CI
  until it is COVERED or EXEMPTED. Gates, tools and owner enablement:
  `docs/operations/native-mcp.md`; follow-ups: ROADMAP item 23.
- **Kept manufacturing bytes.** Fabrication dispatch downloads each render's
  geometry and GOC-1 sidecar from yantra4d, checks their sha256 and keeps
  them in the `pravara-dispatch-artifacts` bucket (`internal/artifactstore`,
  keys `tenants/<tenant>/sha256/<hex>`) before slicing; slicing still reads
  from yantra4d. Kept bytes are never deleted: the store has no delete and
  is write-once. With `DISPATCH_ENABLED=true` the API refuses to start
  without the bucket Secret. See `docs/operations/fabrication-dispatch.md`
  «Kept manufacturing bytes».
- **Cost events.** `internal/costevents` pushes job consumption to Dhanam
  (`POST /v1/cost-events`, source `pravara`) as quantity-only `consumption`
  events: never `amount_minor`, `currency`, `fx` or `unit_value_minor`
  (Pravara never values consumption, ruling C12). Durable outbox
  `cost_event_outbox` (migration 034, not applied by the deploy). Off unless
  `PRAVARA_COST_EVENTS_ENABLED=true`, and **only the owner turns it on**.
  The wire rules are pinned to Dhanam contract v1.1 in
  `internal/costevents/contract.go`; change them only with Dhanam's contract.
- **Migrations and deploys.** A merge to `main` is the production deploy, and
  production migrations are applied by hand. `pravara-api` therefore stays
  **not ready** until the database records every migration its build embeds
  (`internal/db/schema_guard.go`, `docs/operations/schema-guard.md`); the
  previous pod keeps serving meanwhile. Write every migration to be
  compatible with the code before it, apply it before merging when you can,
  and never record a version in `schema_migrations` without running its file.
  Owner steps: `docs/operations/cost-events.md`; follow-ups: ROADMAP item 24.
- **Pending work.** The one canonical list is ROADMAP.md
  [«Pending work and roadmap ahead»](./ROADMAP.md#pending-work-and-roadmap-ahead).
  Don't start a second list here, in README or in the llms files.
- **Public repository.** No internal hostnames, cluster or tunnel ids, client
  names or unfixed-vulnerability detail in docs, PRs or commits. Write
  "(tracked privately)" instead.
- **ECOSYSTEM.md is generated** by enclii's
  `docs/templates/ecosystem/generator.py`. Do not hand-edit it.

## Commercial pipeline state (2026-11-26)

What is true for Pravara MES at the stages of MADFAM's commercial pipeline
that reach it, read on `main` and against the public hosts on 2026-11-26:

- **Conversion.** Dhanam's public catalogue marks the Starter, Growth and
  Enterprise tiers purchasable. Self-serve payment is not yet enabled: every
  Dhanam checkout link opens the MADFAM booking page.
- **Fulfillment.** Forj's paid storefront orders reach Pravara through
  `POST /v1/orders` with an API key (README.md
  [«Related repositories / contracts»](./README.md#related-repositories--contracts));
  this path is in code and was not checked live. Accepted Cotiza quotes reach
  Pravara through `POST /v1/webhooks/cotiza` once Cotiza's sender follows
  [`docs/contracts/cotiza-order-intake.v1.json`](./docs/contracts/cotiza-order-intake.v1.json)
  and its machine client is provisioned; until then they do not become
  Pravara orders (2026-11-27; ROADMAP item 1 in
  [«Pending work and roadmap ahead»](./ROADMAP.md#pending-work-and-roadmap-ahead)).
  The Cotiza line in `ECOSYSTEM.md` still says no call exists; it is fixed in
  enclii's generator, not here (ROADMAP item 19).

Cross-repo source: the
[2026-11-26 business pipeline audit](https://github.com/madfam-org/internal-devops/blob/main/audits/2026-11-26-business-pipeline/README.md)
in `internal-devops` (private).

---

## Legacy CLAUDE.md guidance imported on 2026-05-13

> **Note (2026-10-02):** the public front door at the site root is now the
> standalone `apps/pravara-landing` app (see its README). The `/landing` route
> and components in `apps/pravara-ui` described below remain during the
> transition, and `landing-contract.test.tsx` still guards them.

<!-- BEGIN LEGACY_CLAUDE_IMPORT -->

# CLAUDE.md

> **Stub**: This is a minimal CLAUDE.md created to anchor pricing + PMF cross-references for the Pravara MES product. The operator will fill in project overview, architecture, and development commands.

## Pricing & PMF Anchoring

- **Pricing source-of-truth**: `internal-devops/decisions/2026-04-25-tulana-ecosystem-pricing.md`. Pravara MES tiers (Tulana v0.1 recommended, MXN/mo): Starter 4,999 / Growth 14,999 / Enterprise 49,999. Confidence: low — needs validation with real users.
- **PMF measurement**: per RFC 0013, NPS + Sean Ellis + retention via `@madfam/pmf-widget` → Tulana `/v1/pmf/*` endpoints. Composite PMF Score informs price moves + sunset decisions.

## Marketing landing — `mes.madfam.io/landing`

Public marketing surface lives at `apps/pravara-ui/app/landing/` (own layout, no auth gate). Composition is in `apps/pravara-ui/components/landing/marketing-landing.tsx`. Section order is the conversion funnel: Hero → LogoBar (compatibility credibility) → ProblemStatement (4 pain cards) → PersonaCards (small-shop / factory / enterprise self-select, mapped to the 3 pricing tiers) → FeatureGrid (6 capabilities) → TrustBar (8 certification badges) → Pricing (Tulana v0.1 tiers) → CtaSection (lead-capture form, mailto-fallback until /api/demo-request lands) → Footer.

**Why `app/page.tsx` redirects to `/landing` instead of `/dashboard`**: cold visitors should hit marketing first; the auth-gated dashboard is one click in via "Iniciar sesión" on the nav. Mirrors the CEQ pattern (`ceq/apps/studio/src/app/landing/page.tsx`).

**CTA today**: every "Solicitar demo" button anchors to `#demo`. The CtaSection form is currently mailto-based (`ventas@madfam.io`) since the `/api/demo-request` server endpoint isn't wired yet — when the backend ships, swap the handler in `cta-section.tsx`. Form UI doesn't change.

**Tests**: `apps/pravara-ui/components/landing/__tests__/landing-contract.test.tsx` enforces:
- TrustBar: 8 badges in canonical order (ISO 9001, ISO 13849-1, ISO 27001, GDPR, NOM-151, MQTT 5.0, Multi-tenant RLS, 99.9% SLA)
- Pricing: 3 Tulana tiers with documented MXN prices ($4,999 / $14,999 / $49,999)
- Hero: "Solicitar demo" CTA points at `#demo`
- LogoBar: compatibility list matches the runtime protocol surface

Adding a tier, badge, or compat entry requires updating this test in the same PR (mirrors the karafiel#46 contract pattern). Keeps marketing copy from drifting out of sync with what the product actually does.

**Brand tone**: Spanish (es-MX) by default, relief-focused not feature-first. Pain → relief, not "leverage synergies." Same voice as Karafiel's landing.

<!-- END LEGACY_CLAUDE_IMPORT -->
