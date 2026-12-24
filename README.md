# PravaraMES

> [!IMPORTANT]
> MADFAM-ENCLII-FIRST-LEGACY-RAW v1: This document contains legacy raw infrastructure command examples.
> Routine production operations must use Enclii web, API, or CLI. Treat raw
> `kubectl`, `helm`, SSH, provider CLI/API, `docker exec`, and direct container
> access as platform bootstrap or documented break-glass only, and record any
> missing Enclii adapter gap.


Cloud-native Manufacturing Execution System (MES) for the MADFAM ecosystem.

## Overview

PravaraMES is a unified, event-driven platform optimized for phygital (physical+digital) manufacturing workflows. It replaces fragmented, vendor-locked legacy MES systems with a modern, cloud-native architecture.

### 🎯 Digital Twin Completion: 97%

The system now features complete multi-tool 3D printing support with real-time physics simulation, printer connection management, and comprehensive visualization for FDM, laser, CNC, and pen plotting operations.

### Key Features

- **Universal Machine Connectivity** - Support for 95%+ of digital fabrication machines
- **Protocol Adapters** - GRBL, Marlin, OctoPrint, Ruida, LinuxCNC, Industrial CNCs
- **Agent-Based Task Management** - Intelligent task routing with human-in-the-loop control
- **Machine Discovery** - Automatic detection via mDNS, USB, and network scanning
- **Unified Namespace (UNS)** - Event-driven architecture replacing ISA-95 hierarchy
- **Multi-Tenant** - PostgreSQL Row-Level Security for secure data isolation
- **Real-Time Telemetry** - MQTT-based machine data ingestion via EMQX
- **Real-Time Updates** - WebSocket-based live UI updates via Centrifugo
- **Kanban Scheduling** - Visual drag-and-drop work-in-progress tracking
- **Quality Management** - COC/COA certificates, inspections, batch traceability
- **Usage-Based Billing** - Per-tenant resource tracking and billing metrics
- **Janua SSO** - OAuth 2.0/OIDC authentication with RS256 JWT
- **Zero-Trust Security** - Network policies, RBAC, pod security standards, rate limiting
- **Digital Twin** - Real-time 3D factory floor visualization with physics simulation
- **Video Streaming** - WebRTC-based live camera feeds with recording capabilities
- **AI/ML Orchestration** - Predictive maintenance, anomaly detection, quality prediction
- **Process Optimization** - AI-driven parameter optimization for efficiency gains
- **Snapmaker/Luban Integration** - Native support for Snapmaker 3D printers with Luban slicing
- **OctoPrint Connectivity** - Full integration with OctoPrint-managed 3D printers
- **FullControl GCODE** - Advanced G-code visualization with material physics simulation
- **Yantra4D Integration** - Import parametric hyperobjects, auto-create products/BOM/work instructions
- **Dynamic Machine Registration** - Runtime-registerable machine definitions with DB persistence
- **Tezca Legal Intelligence** - Mexican law compliance via Tezca API with webhook-driven updates

## Architecture

```
┌───────────────────────────────────────────────────────────────────────────┐
│                              PravaraMES                                    │
├───────────────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐  │
│  │ pravara-api │  │ pravara-ui  │  │  telemetry- │  │ pravara-gateway │  │
│  │  (Go/Gin)   │  │ (Next.js)   │  │   worker    │  │  (Centrifugo)   │  │
│  │  :4500      │  │  :4501      │  │  (Go/MQTT)  │  │     :8000       │  │
│  └──────┬──────┘  └──────┬──────┘  └──────┬──────┘  └───────┬─────────┘  │
│         │                │                │                  │            │
│         │                │ WebSocket      │                  │            │
│         │                └────────────────┼──────────────────┘            │
│         │                                 │                               │
│         └─────────────────────────────────┘                               │
│                          │                                                │
│  ┌───────────────────────┴────────────────────────────────────────────┐  │
│  │            PostgreSQL + Redis (Pub/Sub) + EMQX (MQTT)               │  │
│  └─────────────────────────────────────────────────────────────────────┘  │
└───────────────────────────────────────────────────────────────────────────┘
```

### Tech Stack

| Layer | Technology |
|-------|------------|
| **Backend API** | Go 1.25 (toolchain 1.25.14) + Gin |
| **Frontend** | Next.js 15 (pravara-ui, landing) / Next.js 16 (admin) + React 19 + Radix UI + Tailwind CSS |
| **3D Visualization** | Three.js + React Three Fiber |
| **Video Streaming** | WebRTC + FFmpeg |
| **ML/AI** | Python + FastAPI + TensorFlow + Scikit-learn |
| **Database** | PostgreSQL 16 with Row-Level Security |
| **Cache/Pub-Sub** | Redis 7 |
| **Real-Time Gateway** | Centrifugo v5 (WebSocket) |
| **Auth** | Janua SSO (OIDC, RS256 JWT) |
| **Parametric Design** | Yantra4D (hyperobject import) |
| **IIoT Broker** | EMQX (MQTT 5.0) |
| **Storage** | Cloudflare R2 (S3-compatible) |
| **Metrics** | Prometheus + AlertManager |
| **Deploy** | enclii GitOps + Kubernetes |

## Quick Start

### Prerequisites

- Go 1.24+
- Node.js 20+
- pnpm 9+
- Docker & Docker Compose

### Development Setup

```bash
# Clone the repository
git clone https://github.com/madfam-org/pravara-mes.git
cd pravara-mes

# Copy environment configuration
cp .env.example .env

# Start infrastructure (PostgreSQL, Redis, EMQX)
make docker-up

# Run database migrations
make migrate

# Start all services in development mode
make dev
```

### Environment Variables

The examples below are placeholders only. Production and staging values must be
managed through Enclii secrets backed by Lockbox/Vault/ESO; do not paste live
machine, database, broker, or webhook credentials into docs, issues, PRs, CI
logs, or LLM chat.

```bash
# API Configuration
PRAVARA_ENVIRONMENT=development
PRAVARA_LOG_LEVEL=info
PRAVARA_SERVER_PORT=4500

# Database
PRAVARA_DATABASE_HOST=localhost
PRAVARA_DATABASE_PORT=5432
PRAVARA_DATABASE_USER=pravara
PRAVARA_DATABASE_PASSWORD=replace-with-local-database-password
PRAVARA_DATABASE_NAME=pravara_mes
PRAVARA_DATABASE_SSLMODE=disable

# Auth (Janua SSO)
PRAVARA_AUTH_ISSUER=https://auth.janua.io/realms/madfam
PRAVARA_AUTH_AUDIENCE=pravara-api

# MQTT (EMQX)
PRAVARA_MQTT_BROKER=localhost
PRAVARA_MQTT_PORT=1883
PRAVARA_MQTT_USERNAME=pravara
PRAVARA_MQTT_PASSWORD=replace-with-local-mqtt-password

# Redis
PRAVARA_REDIS_HOST=localhost
PRAVARA_REDIS_PORT=6379

# Native MCP (POST /mcp): off by default; only the owner turns it on
PRAVARA_MCP_ENABLED=false
PRAVARA_MCP_RATE_PER_MINUTE=60
PRAVARA_MCP_BURST=10

# Idempotency-Key on the terminal's writes: days a used key is remembered
# (docs/operations/shop-floor-terminal.md)
PRAVARA_IDEMPOTENCY_RETENTION_DAYS=35

# Job consumption to Dhanam as quantity-only cost events: off by default;
# only the owner turns it on (docs/operations/cost-events.md)
PRAVARA_COST_EVENTS_ENABLED=false
PRAVARA_COST_EVENTS_DRY_RUN=false
PRAVARA_COST_EVENTS_TENANT_ID=
PRAVARA_COST_EVENTS_START_DATE=
PRAVARA_COST_EVENTS_DHANAM_URL=
PRAVARA_COST_EVENTS_CLIENT_ID=
PRAVARA_COST_EVENTS_CLIENT_SECRET=
```

## Services

| Service | Port (local) | Description | Deployed |
|---------|------|-------------|----------|
| pravara-api | 4500 | REST API (Go/Gin) | Yes |
| pravara-ui | 4501 | Web Dashboard (Next.js) | Yes |
| pravara-admin | — | Admin console (Next.js 16, `apps/admin`) | Yes |
| pravara-landing | — | Public marketing site (Next.js) | Yes |
| telemetry-worker | 4502 | MQTT Telemetry Processor | Yes |
| pravara-gateway | 8000 | Real-Time WebSocket Gateway (Centrifugo) | Yes |
| visualization-engine | 4205 | 3D Factory Visualization (Go) | No |
| video-streaming | 4206 | WebRTC Video Streaming (Go); does not build today | No |
| ml-orchestrator | 4207 | ML/AI Pipeline (Python/FastAPI) | No (`replicas: 0`) |
| luban-bridge | 4507 | Snapmaker/Luban Integration (Node.js) | No |
| octoprint-connector | 4508 | OctoPrint Manager (Python/FastAPI) | No |

"Deployed" means the image is built by `build-deploy.yml` or `deploy-admin.yml`
and pinned in `infra/k8s/production/kustomization.yaml`; see
[Deployment](#deployment). Open work on the undeployed services is in
[ROADMAP.md, «Pending work and roadmap ahead»](./ROADMAP.md#pending-work-and-roadmap-ahead).

## Project Structure

```
pravara-mes/
├── apps/
│   ├── pravara-api/              # Go API server
│   │   ├── cmd/api/              # Entry point
│   │   └── internal/
│   │       ├── api/              # HTTP handlers
│   │       ├── auth/             # Janua OIDC integration
│   │       ├── config/           # Configuration
│   │       ├── db/               # Database layer
│   │       │   ├── migrations/   # SQL migrations
│   │       │   └── repositories/ # Data access
│   │       ├── middleware/       # HTTP middleware
│   │       ├── pubsub/           # Redis event publishing
│   │       └── services/         # Business logic
│   │
│   ├── pravara-ui/               # Next.js dashboard
│   │   ├── app/                  # App router pages
│   │   │   ├── (protected)/      # Auth-required pages
│   │   │   │   ├── kanban/       # Kanban board
│   │   │   │   ├── orders/       # Order management
│   │   │   │   └── machines/     # Machine monitoring
│   │   │   └── login/            # Authentication
│   │   ├── components/           # React components
│   │   │   ├── kanban/           # Kanban board components
│   │   │   └── ui/               # Radix UI primitives
│   │   ├── lib/                  # Utilities & API client
│   │   │   └── realtime/         # WebSocket client & types
│   │   ├── hooks/                # React hooks (incl. realtime)
│   │   └── stores/               # Zustand state stores
│   │
│   ├── telemetry-worker/         # MQTT processor
│   │   ├── cmd/worker/           # Entry point
│   │   └── internal/
│   │       ├── config/           # Worker configuration
│   │       ├── db/               # Database operations
│   │       └── mqtt/             # MQTT handler & event publishing
│   │
│   ├── visualization-engine/     # 3D visualization & physics
│   │   ├── cmd/server/           # HTTP/WebSocket server
│   │   └── internal/
│   │       ├── models/           # 3D model management
│   │       ├── physics/          # Physics simulation engine
│   │       ├── yantra4d/         # Yantra4D API client
│   │       └── websocket/        # Real-time updates
│   │
│   ├── video-streaming/          # WebRTC video service
│   │   ├── cmd/server/           # WebRTC signaling server
│   │   └── internal/
│   │       ├── camera/           # Camera discovery & management
│   │       ├── rtc/              # WebRTC peer connections
│   │       └── recording/        # Video recording service
│   │
│   ├── ml-orchestrator/          # AI/ML service (Python)
│   │   ├── models/               # ML models
│   │   │   ├── predictive_maintenance.py
│   │   │   ├── anomaly_detection.py
│   │   │   ├── quality_prediction.py
│   │   │   └── process_optimizer.py
│   │   ├── services/             # ML services
│   │   │   ├── training_service.py
│   │   │   ├── inference_service.py
│   │   │   └── telemetry_service.py
│   │   └── main.py               # FastAPI application
│   │
│   └── pravara-gateway/          # Real-time WebSocket gateway
│       ├── config.json           # Centrifugo configuration
│       └── Dockerfile
│
├── packages/
│   ├── sdk-go/                   # Shared Go types
│   │   └── pkg/types/            # Domain models
│   └── ui-components/            # Shared React components
│
├── infra/
│   └── k8s/                      # Kubernetes manifests
│       ├── base/                 # Kustomize base
│       │   ├── namespace.yaml
│       │   ├── configmap.yaml
│       │   ├── secrets.yaml
│       │   ├── postgres.yaml
│       │   ├── redis.yaml
│       │   ├── emqx.yaml
│       │   ├── centrifugo.yaml   # WebSocket gateway
│       │   └── ingress.yaml      # External routing
│       └── production/           # Production overlays
│
├── scripts/                      # Automation scripts
├── docker-compose.yml            # Local development stack
├── go.work                       # Go workspace
├── Makefile                      # Build commands
└── services.json                 # CI/CD service registry
```

## API Documentation

### Health Endpoints (No Auth Required)

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Full health check (DB, Redis, MQTT) |
| GET | `/health/live` | Kubernetes liveness probe |
| GET | `/health/ready` | Kubernetes readiness probe |

### Orders API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/orders` | List orders with pagination |
| POST | `/v1/orders` | Create new order (optional `engagement_slug`) |
| GET | `/v1/orders/:id` | Get order by ID |
| PATCH | `/v1/orders/:id` | Update order (`engagement_slug`: set, or `""` to clear) |
| DELETE | `/v1/orders/:id` | Delete order |
| GET | `/v1/orders/:id/items` | List order items |
| POST | `/v1/orders/:id/items` | Add item to order |

### Webhooks API

Inbound webhooks sit under the authenticated `/v1` group (Janua JWT or
`X-API-Key`) and, when the matching secret is set, also verify a per-sender
HMAC-SHA256 signature header.

| Method | Endpoint | Signature header | Description |
|--------|----------|------------------|-------------|
| POST | `/v1/webhooks/cotiza` | `X-Cotiza-Signature` | Cotiza order events (`order.created`/`confirmed`/`updated`/`cancelled`), idempotent on `order.id`. Wire contract: [docs/contracts/cotiza-order-intake.v1.json](docs/contracts/cotiza-order-intake.v1.json); see [Related repositories / contracts](#related-repositories--contracts) |
| POST | `/v1/webhooks/dhanam` | `X-Dhanam-Signature` | Dhanam billing events |
| POST | `/v1/webhooks/forgesight` | `X-ForgeSight-Signature` | ForgeSight benchmark events, **reference only**: each item is logged and counted (`pravara_api_forgesight_reference_items_total`); inventory `unit_cost`, stock and items are never written from it |
| POST | `/v1/webhooks/tezca` | `X-Tezca-Signature` (`sha256=<hex>`) | Tezca law-change notifications |

### Webhook Subscriptions API

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/v1/webhooks/subscriptions` | Create webhook subscription |
| GET | `/v1/webhooks/subscriptions` | List webhook subscriptions |
| GET | `/v1/webhooks/subscriptions/:id` | Get subscription by ID |
| PATCH | `/v1/webhooks/subscriptions/:id` | Update subscription |
| DELETE | `/v1/webhooks/subscriptions/:id` | Delete subscription |
| GET | `/v1/webhooks/subscriptions/:id/deliveries` | List deliveries for subscription |

### API Keys API

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/v1/api-keys` | Create API key |
| GET | `/v1/api-keys` | List API keys |
| DELETE | `/v1/api-keys/:id` | Revoke API key |

### Event History API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/events` | List events with pagination |
| GET | `/v1/events/types` | Get available event types |
| GET | `/v1/events/:id` | Get event by ID |
| GET | `/v1/events/stream` | Server-Sent Events stream |

### Data Feeds API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/feeds/crm/orders` | CRM order feed |
| GET | `/v1/feeds/crm/orders/:id/timeline` | Order timeline |
| GET | `/v1/feeds/crm/orders/:id/status` | Order status |
| GET | `/v1/feeds/social/milestones` | Social milestones feed |
| GET | `/v1/feeds/social/stats` | Social statistics |
| GET | `/v1/feeds/social/highlights` | Social highlights |
| GET | `/v1/feeds/status/detailed` | Detailed component status |
| GET | `/v1/feeds/status/incidents` | Active incidents |

### Tasks API (Kanban)

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/tasks` | List tasks |
| GET | `/v1/tasks/board` | Get Kanban board data |
| POST | `/v1/tasks` | Create task |
| GET | `/v1/tasks/:id` | Get task by ID |
| PATCH | `/v1/tasks/:id` | Update task |
| POST | `/v1/tasks/:id/move` | Move task (honours `Idempotency-Key`): `status`; optional `from_status` (409 `status_conflict` with `current_status` when the task is elsewhere, nothing changes) and `position` (end of the target column when absent) |
| POST | `/v1/tasks/:id/assign` | Assign task to user |
| DELETE | `/v1/tasks/:id` | Delete task |
| GET | `/v1/tasks/:id/commands` | Get command history for task |
| POST | `/v1/tasks/:id/consumption` | Report actual material or machine minutes (people only; relieves stock) |

### Job Consumption API

Quantities only, no cost. Rules: [docs/operations/job-consumption.md](docs/operations/job-consumption.md).

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/jobs/consumption` | Per-job material and machine-minute rows (`actual`/`estimate`), with the order's `engagement_slug` and the material's `registry_code`; filters `from`, `to`, `task_id`, `order_id`, `engagement_slug` |
| GET | `/v1/jobs/consumption/coverage` | Material rows with and without a registry code, and the unresolved codes |
| POST | `/v1/jobs/consumption/:id/corrections` | Append-only operator correction of a recorded row (people only; moves stock by the difference) |
| POST | `/v1/print-jobs/:id/complete` | An operator marks a print job finished and its actual consumption is recorded (people only; reaches no machine) |

### Inventory registry, receipts and counts (RFC 0058 wave 1)

Quantities only, no cost. Material code registry with aliases and unit conversions, receipts with invoice evidence (CFDI UUID and line, or `no_invoice`), batch lots linked to stock, physical counts whose differences are their own `adjustment`, and conversion gaps (a quantity with no conversion is recorded and moves no stock). Writes are people only. Full HTTP contract: [docs/operations/inventory.md](docs/operations/inventory.md).

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET, POST | `/v1/inventory/materials` | List / register material codes |
| GET, PATCH | `/v1/inventory/materials/:id` | Registry entry with aliases and conversions / change it (the code never changes) |
| POST | `/v1/inventory/materials/:id/aliases` | Name a material by another code |
| POST | `/v1/inventory/materials/:id/conversions` | Add a unit conversion; posts what waited for it |
| GET | `/v1/inventory/materials/unlinked` | Items, lots and consumption codes not in the registry |
| GET | `/v1/inventory/conversion-gaps` | Quantities waiting for a unit conversion |
| GET, POST | `/v1/inventory/receipts` | List / record receipts |
| GET | `/v1/inventory/receipts/:id` | One receipt |
| GET, POST | `/v1/inventory/counts` | List / open physical counts (one opening count per tenant) |
| GET | `/v1/inventory/counts/summary` | How long ago stock was counted (the stalest active material) and how the last count ended (totals and dates, no rows) |
| GET | `/v1/inventory/counts/:id` | A count with its lines |
| POST | `/v1/inventory/counts/:id/lines` | Record a counted material |
| POST | `/v1/inventory/counts/:id/close` | Close: post differences (idempotent) |

### Cost events to Dhanam

Pravara pushes each completed job's material consumption to Dhanam's `POST /v1/cost-events` as quantity-only `cost.event.v1` `consumption` events (source `pravara`; never an amount, currency or FX: Dhanam values consumption). Deterministic ids (a correction updates the same event), a durable tenant-scoped outbox (`cost_event_outbox`, migration 034) with retry and backoff, a dry run, Janua `client_credentials` with scope `dhanam-cost-events:write`. **Off by default:** `PRAVARA_COST_EVENTS_ENABLED` unset → nothing is built or sent; the owner turns it on. Details and owner steps: [docs/operations/cost-events.md](docs/operations/cost-events.md).

### Native MCP (agents)

`POST /mcp` on the API host is a native MCP endpoint (Streamable HTTP, JSON-RPC 2.0, stateless) for agents reading the cost ledger's inputs. Quantities only, never money. **Off by default:** `PRAVARA_MCP_ENABLED` unset → 404; the owner turns it on. Janua machine tokens only (`client_credentials`, audience `pravara-api`, org-bound so the token carries `tenant_id`), scope **`pravara-cogs:read`**; tools run in the token's tenant exactly like HTTP requests. Details, gates, coverage contract and owner enablement: [docs/operations/native-mcp.md](docs/operations/native-mcp.md).

| Tool | Same read as | Returns |
|------|--------------|---------|
| `mes_job_consumption(from, to, task_id?, order_id?, engagement_slug?, limit?, offset?)` | `GET /v1/jobs/consumption` | Per-job material and machine-minute quantities with the material's registry code and the order's engagement slug (no `recorded_by`) |
| `mes_inventory_levels(material_code?, limit?, offset?)` | `GET /v1/inventory` | On hand, reserved, available and reorder point per SKU, with its material registry code (no unit cost or currency) |
| `mes_count_totals()` | `GET /v1/inventory/counts/summary` | The day of the stalest active material, the last closed count's day and lines per result, active materials, those never counted and those not in that count, open conversion gaps (totals and dates only) |

Tool names use underscores (Claude accepts only `^[a-zA-Z0-9_-]{1,64}$`); each title carries the catalog name (`mes.job_consumption`, `mes.inventory_levels`, `mes.count_totals`). No write tools. One `mcp.call` audit line per request (client, tool, outcome, latency, `args_sha256`; never the arguments); per-client rate limit `PRAVARA_MCP_RATE_PER_MINUTE` (60) / `PRAVARA_MCP_BURST` (10).

#### Kanban-Machine Automation

When a task with an assigned machine is moved to `in_progress`, PravaraMES automatically:

1. **Validates the machine** - Checks machine status and MQTT topic configuration
2. **Dispatches `start_job` command** - Sends command via Redis → MQTT pipeline
3. **Tracks command lifecycle** - Records command in `task_commands` table
4. **Updates UI in real-time** - Publishes events via Centrifugo

When the machine completes the job (sends ACK with `job_completed: true`):

1. **Updates command status** - Marks command as `completed`
2. **Moves task automatically** - Transitions task to `quality_check` status
3. **Notifies UI** - Publishes `task.job_completed` event

**Machine Validation Rules**:

| Machine Status | Can Start Job? | Behavior |
|----------------|----------------|----------|
| `online` / `idle` | Yes | Command dispatched immediately |
| `offline` | Yes (with warning) | Command queued for when machine connects |
| `running` | Yes (with warning) | Command queued after current job |
| `error` | No | Blocked - requires maintenance |
| `maintenance` | No | Blocked - machine unavailable |

**Command Lifecycle Events**:

| Event Type | Description |
|------------|-------------|
| `task.job_started` | Command sent to machine |
| `task.job_completed` | Machine finished job successfully |
| `task.job_failed` | Machine reported job failure |
| `task.blocked` | Task blocked due to machine error |

### Machines API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/machines` | List machines |
| POST | `/v1/machines` | Register machine |
| GET | `/v1/machines/:id` | Get machine by ID |
| PATCH | `/v1/machines/:id` | Update machine |
| DELETE | `/v1/machines/:id` | Delete machine |
| GET | `/v1/machines/:id/telemetry` | Get telemetry data |
| POST | `/v1/machines/:id/heartbeat` | Update heartbeat |
| POST | `/v1/machines/:id/command` | Send command to machine |

#### Machine Commands

Send commands to digital fabrication machines (3D printers, CNC, laser cutters):

```json
POST /v1/machines/:id/command
{
  "command": "start_job",
  "parameters": {
    "file_path": "/gcode/part001.gcode"
  },
  "task_id": "optional-task-uuid",
  "order_id": "optional-order-uuid"
}
```

**Supported Commands**:

| Command | Description | Parameters |
|---------|-------------|------------|
| `start_job` | Start a job | `file_path` (optional) |
| `pause` | Pause current job | - |
| `resume` | Resume paused job | - |
| `stop` | Stop current job | - |
| `home` | Home all axes | - |
| `calibrate` | Run calibration | - |
| `emergency_stop` | Emergency stop | - |
| `preheat` | Preheat (3D printers) | `temperature`, `bed_temp` |
| `cooldown` | Cooldown (3D printers) | - |
| `load_file` | Load file to machine | `file_path` |
| `unload_file` | Unload current file | - |
| `set_origin` | Set work origin (CNC) | `x`, `y`, `z` (optional) |
| `probe` | Run probe cycle (CNC) | - |

### Real-Time API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/realtime/token` | Get Centrifugo connection token |
| POST | `/v1/realtime/auth` | Proxy auth for Centrifugo connect |
| POST | `/v1/realtime/subscribe` | Proxy auth for channel subscription |

### Telemetry API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/telemetry` | List telemetry with filters |
| GET | `/v1/telemetry/aggregated` | Get aggregated metrics |
| GET | `/v1/telemetry/latest` | Get latest metric value |
| POST | `/v1/telemetry/batch` | Batch insert telemetry (max 1000) |

### Quality Management API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/quality/certificates` | List quality certificates |
| POST | `/v1/quality/certificates` | Create certificate |
| GET | `/v1/quality/certificates/:id` | Get certificate by ID |
| PATCH | `/v1/quality/certificates/:id` | Update certificate |
| DELETE | `/v1/quality/certificates/:id` | Delete certificate |
| GET | `/v1/quality/inspections` | List inspections |
| POST | `/v1/quality/inspections` | Create inspection |
| GET | `/v1/quality/inspections/:id` | Get inspection by ID |
| PATCH | `/v1/quality/inspections/:id` | Update inspection |
| POST | `/v1/quality/inspections/:id/complete` | Complete inspection with result |
| GET | `/v1/quality/batches` | List batch lots |
| POST | `/v1/quality/batches` | Create batch lot |
| GET | `/v1/quality/batches/lookup` | One lot by its exact `lot_number`, with its stock item's SKU and registry material code (a shop-floor terminal's read; [docs/operations/shop-floor-terminal.md](docs/operations/shop-floor-terminal.md)) |
| GET | `/v1/quality/batches/:id` | Get batch lot by ID |
| PATCH | `/v1/quality/batches/:id` | Update batch lot |

### Billing API

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/billing/usage` | Get tenant usage summary |
| GET | `/v1/billing/usage/daily` | Get daily usage breakdown |

### 3D Printing APIs

#### Luban Bridge API (Port 4507)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/project/import` | Import Luban project file |
| POST | `/api/project/slice` | Slice STL to G-code |
| POST | `/api/machine/discover` | Discover Snapmaker machines |
| POST | `/api/machine/:id/connect` | Connect to Snapmaker printer |
| POST | `/api/machine/:id/command` | Send G-code command |
| POST | `/api/gcode/analyze` | Analyze G-code file |
| WS | `/ws?machineId=<id>` | Real-time machine telemetry |

#### OctoPrint Connector API (Port 4508)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/instances` | Add OctoPrint instance |
| GET | `/instances/:id/status` | Get printer status |
| POST | `/instances/:id/print/start` | Start print |
| POST | `/instances/:id/print/pause` | Pause print |
| WS | `/ws/:instance_id` | Real-time status updates |

## MQTT Topics (Unified Namespace)

PravaraMES uses the Unified Namespace (UNS) pattern for MQTT topics:

```
{tenant}/{site}/{area}/{line}/{machine}/{metric}

# Examples
madfam/hel/production/line-1/cnc-01/temperature
madfam/hel/production/line-1/cnc-01/spindle_speed
madfam/hel/production/line-1/cnc-01/power

# Commands
madfam/hel/production/line-1/cnc-01/cmd/start

# Events
madfam/hel/production/line-1/cnc-01/event/job_completed
```

### Telemetry Payload Schema

```json
{
  "timestamp": "2026-03-01T15:30:00.000Z",
  "machine_id": "cnc-01",
  "metric_type": "temperature",
  "value": 45.2,
  "unit": "celsius",
  "metadata": {
    "sensor_id": "S001",
    "location": "spindle"
  }
}
```

### Supported Metric Types

| Metric Type | Units | Description |
|-------------|-------|-------------|
| temperature | celsius, fahrenheit | Machine temperature |
| power | watts, kilowatts | Power consumption |
| spindle_speed | rpm | Spindle rotation speed |
| feed_rate | mm/min | Feed rate |
| vibration | g | Vibration level |
| current | amps | Electrical current |
| voltage | volts | Electrical voltage |
| pressure | psi, bar | Hydraulic/pneumatic pressure |
| humidity | percent | Ambient humidity |
| cycle_count | count | Production cycles |
| uptime | hours | Machine uptime |

## Real-Time WebSocket (Centrifugo)

PravaraMES uses Centrifugo for real-time WebSocket communication. Events are published via Redis Pub/Sub.

### Channel Namespaces

| Channel | Events | Description |
|---------|--------|-------------|
| `machines:{tenant_id}` | status_changed, heartbeat, created, updated, deleted, command_sent, command_ack, command_failed | Machine status and command updates |
| `machines:{tenant_id}:{machine_id}` | command_sent, command_ack, command_failed | Machine-specific command events |
| `tasks:{tenant_id}` | moved, assigned, created, updated, deleted, completed | Task/Kanban updates |
| `orders:{tenant_id}` | status_changed, created, updated, deleted | Order status changes |
| `telemetry:{tenant_id}` | telemetry_batch | Real-time telemetry data |
| `notifications:{tenant_id}` | alert, warning, info | System notifications |

### Event Payload Schema

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "machine.status_changed",
  "tenant_id": "123e4567-e89b-12d3-a456-426614174000",
  "timestamp": "2026-03-01T15:30:00.000Z",
  "data": {
    "machine_id": "cnc-01-uuid",
    "machine_name": "CNC-01",
    "old_status": "idle",
    "new_status": "running",
    "updated_at": "2026-03-01T15:30:00.000Z"
  }
}
```

### Frontend Integration

```typescript
// Connect to real-time updates
import { useRealtimeConnection, useMachineUpdates } from '@/hooks';

function Dashboard() {
  const { isConnected } = useRealtimeConnection();

  // Auto-updates React Query cache on machine events
  useMachineUpdates({
    onStatusChange: (data) => console.log('Machine status:', data),
  });

  return <div>Connected: {isConnected ? 'Yes' : 'No'}</div>;
}
```

## Database Schema

### Multi-Tenancy with Row-Level Security

```sql
-- All tables include tenant_id for RLS
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orders
    USING (tenant_id = current_setting('app.current_tenant_id')::UUID);
```

### Core Tables

- **tenants** - Multi-tenant organizations
- **users** - User accounts (linked to Janua SSO)
- **orders** - Customer orders (Cotiza integration)
- **tasks** - Kanban tasks with position management
- **machines** - Machine registry with MQTT topics
- **telemetry** - Time-series machine telemetry
- **event_outbox** - Persisted events for webhook dispatch
- **webhook_subscriptions** - Outbound webhook configurations
- **webhook_deliveries** - Webhook delivery tracking with retry
- **api_keys** - API key authentication (SHA-256, scope-based, rate-limited)
- **health_snapshots** - Component health tracking for status page integration
- **invoices** - Invoice records per order

### Status Enums

**Order Status**: `received` → `confirmed` → `in_production` → `quality_check` → `ready` → `shipped` → `delivered` | `cancelled`

**Task Status**: `backlog` → `queued` → `in_progress` → `quality_check` → `completed` | `blocked`

**Machine Status**: `offline` | `online` | `idle` | `running` | `maintenance` | `error`

**Certificate Type**: `coc` (Certificate of Conformance) | `coa` (Certificate of Analysis) | `inspection` | `test_report` | `calibration`

**Inspection Status**: `pending` → `in_progress` → `completed` | `failed`

## Quality Management

PravaraMES includes comprehensive quality management capabilities for manufacturing compliance and traceability.

### Certificate Types

- **COC (Certificate of Conformance)** - Confirms products meet specifications
- **COA (Certificate of Analysis)** - Detailed test results and material composition
- **Inspection Certificate** - Results from quality inspections
- **Test Report** - Specific test procedures and outcomes
- **Calibration Certificate** - Equipment calibration records

### Inspection Workflow

1. **Create Inspection** - Define inspection parameters, type, and assigned inspector
2. **In Progress** - Inspector performs checks and records measurements
3. **Complete** - Submit results with pass/fail status and notes
4. **Certificate Generation** - Automatically generate certificates from passed inspections

### Batch Lot Traceability

Track materials and products through manufacturing:

- Unique batch/lot numbers
- Parent-child batch relationships
- Expiration date tracking
- Material specifications and quantities
- Full audit trail of batch lifecycle

## Security Features

PravaraMES implements defense-in-depth security with multiple layers:

### Zero-Trust Network Policies

- Default deny-all traffic between pods
- Explicit allowlist for inter-service communication
- Namespace isolation with ingress/egress controls
- External traffic restricted to ingress controller only

### Role-Based Access Control (RBAC)

- Service account per microservice with minimal permissions
- Read-only access by default
- Write permissions only where required
- No cross-namespace access

### Pod Security Standards

- Enforced "restricted" security policy
- No privileged containers
- Read-only root filesystems
- Non-root user execution
- Drop all Linux capabilities by default

### Rate Limiting

- **Per-IP Rate Limiting**: 100 requests/minute per IP address
- **Per-Tenant Rate Limiting**: 1000 requests/minute per tenant
- Prevents abuse and ensures fair resource allocation
- Configurable limits via environment variables

## Observability

### Prometheus Metrics

All services expose Prometheus metrics at `/metrics` endpoint:

**API Metrics** (`pravara-api`):
- `pravara_http_requests_total` - HTTP request counter (method, path, status)
- `pravara_http_request_duration_seconds` - Request duration histogram
- `pravara_db_connections_active` - Active database connections
- `pravara_redis_operations_total` - Redis operation counter

**Telemetry Worker Metrics** (`telemetry-worker`):
- `pravara_mqtt_messages_received_total` - MQTT message counter
- `pravara_mqtt_message_processing_duration_seconds` - Processing time
- `pravara_telemetry_points_processed_total` - Telemetry data points

**Billing Metrics**:
- `pravara_usage_api_requests_total` - API usage by tenant
- `pravara_usage_storage_bytes` - Storage usage by tenant
- `pravara_usage_compute_seconds` - Compute time by tenant

### AlertManager Integration

Critical alerts configured for:
- Service health check failures
- Database connection pool exhaustion
- High error rates (>5% of requests)
- MQTT broker disconnection
- Resource quota exceeded per tenant

## Testing

```bash
# Run all tests
make test

# Go modules in go.work (what CI runs, per module)
cd apps/pravara-api && go test ./... -race -short
cd apps/telemetry-worker && go test ./... -race -short
cd apps/machine-adapter && go test ./... -race -short
cd apps/visualization-engine && go test ./... -race -short
cd packages/sdk-go && go test ./... -race -short
cd packages/sparkplug && go test ./... -race -short

# Front ends
cd apps/pravara-ui && npm run test:run
cd apps/pravara-landing && npm run test:run
cd apps/admin && npm test            # vitest run

# Services that are not deployed (not in CI)
cd apps/luban-bridge && npm test     # jest
cd apps/octoprint-connector && pytest
cd apps/ml-orchestrator && pytest    # needs pytest-asyncio

# Run with coverage
make test-coverage
```

What CI gates (`ci.yml`, `pr-validation.yml`): `go vet`, `go test -race -short`,
golangci-lint and gofmt for the five `go.work` modules; lint, typecheck and build
for pravara-ui (its `test:run` step is `continue-on-error`); lint, tests and
build for pravara-landing; and the NetworkPolicy port lint and K8s validation.
admin, luban-bridge, octoprint-connector and ml-orchestrator tests are not in CI.
Known red suites and the plan to gate them are in
[ROADMAP.md, «Pending work and roadmap ahead»](./ROADMAP.md#pending-work-and-roadmap-ahead), items 4–8.

## Deployment

PravaraMES is deployed via the [enclii](https://github.com/madfam-org/enclii) GitOps platform. Merging to `main` is the deploy:

1. `.github/workflows/build-deploy.yml` path-filters the push and rebuilds only
   the changed services among pravara-api, telemetry-worker, pravara-ui,
   pravara-landing and pravara-gateway. `.github/workflows/deploy-admin.yml`
   rebuilds pravara-admin on `apps/admin/**` changes. Both workflows sign the
   images with cosign.
2. Each workflow commits the new image digests to
   `infra/k8s/production/kustomization.yaml` (`deploy: update digests to …`,
   `deploy(admin): update digest to …`).
3. Argo CD auto-syncs `infra/k8s/production`, which renders the resources
   listed in `infra/k8s/base/kustomization.yaml`.

Changes to `**.md` and `docs/**` trigger no build. Nothing else under `apps/`
is built or deployed. Signed-digest pinning is described in
[enclii `docs/runbooks/SIGNED_GITOPS_DIGESTS.md`](https://github.com/madfam-org/enclii/blob/main/docs/runbooks/SIGNED_GITOPS_DIGESTS.md).

Routine production operations (status, logs, rollback, secrets) go through
Enclii; see [ECOSYSTEM.md](./ECOSYSTEM.md). Raw `kubectl apply -k
infra/k8s/production` is break-glass only.

## Related repositories / contracts

| Contract | Pravara side | Other side |
|----------|--------------|------------|
| Operator and API auth (Janua OIDC, RS256 via JWKS, audience checked; API keys run alongside) | `apps/pravara-api/internal/auth/oidc.go`, `internal/middleware/` | [janua `docs/guides/ECOSYSTEM_INTEGRATION.md`](https://github.com/madfam-org/janua/blob/main/docs/guides/ECOSYSTEM_INTEGRATION.md) |
| Cotiza → Pravara order intake (accepted quote becomes an order) | `POST /v1/webhooks/cotiza` with Cotiza's Janua machine token (`pravara-mes:jobs`) and `X-Cotiza-Signature` (`internal/api/webhook_handlers.go`); wire contract [docs/contracts/cotiza-order-intake.v1.json](docs/contracts/cotiza-order-intake.v1.json), held by `internal/api/cotiza_intake_contract_test.go` | [digifab-quoting `pravara-dispatch.service.ts`](https://github.com/madfam-org/digifab-quoting/blob/main/apps/api/src/integrations/pravara/pravara-dispatch.service.ts), written against a verbatim copy of the same file. Until Cotiza's sender change is live it still posts the old route ([ROADMAP item 1](./ROADMAP.md#pending-work-and-roadmap-ahead)) |
| Pravara → PhyndCRM fabrication status (**header drift**) | outbound webhook subscriptions, `X-Pravara-Signature: sha256=<hex>` (`internal/services/webhook_dispatcher.go`) | [phynd-crm `/api/webhooks/pravara`](https://github.com/madfam-org/phynd-crm/blob/main/apps/web/src/app/api/webhooks/pravara/route.ts) verifies `x-webhook-signature`; event names: [phynd-crm `docs/ENGAGEMENT_EVENT_TAXONOMY.md`](https://github.com/madfam-org/phynd-crm/blob/main/docs/ENGAGEMENT_EVENT_TAXONOMY.md) |
| Tezca → Pravara law-change webhook | `POST /v1/webhooks/tezca`, `X-Tezca-Signature: sha256=<hex>` | [tezca `apps/api/tasks.py`](https://github.com/madfam-org/tezca/blob/main/apps/api/tasks.py) (signs and delivers) |
| Forj → Pravara orders; Pravara → Forj status | `POST /v1/orders` with an API key; `order.status_changed` and `task.assignment_failed` via webhook subscriptions (`X-Pravara-Signature`) | forj (private repository) |
| Dhanam billing events; ForgeSight benchmark feed (reference only, never written to inventory) | `POST /v1/webhooks/dhanam` (`X-Dhanam-Signature`); `POST /v1/webhooks/forgesight` (`X-ForgeSight-Signature`) | Dhanam and ForgeSight (private repositories; sender side not re-verified in the 2026-10-02 pass) |
| Shop-floor terminal reads (and, later, operator writes) | `pravara-mes:terminal` routes ([docs/operations/shop-floor-terminal.md](docs/operations/shop-floor-terminal.md)); wire contract [docs/contracts/terminal.v1.json](docs/contracts/terminal.v1.json), held by `internal/api/terminal_contract_test.go` | the terminal's software (private repository), written against the same file |
| Karafiel CFDI on completed jobs | not wired; see [ROADMAP pending item 18](./ROADMAP.md#pending-work-and-roadmap-ahead) | Karafiel (private repository) |
| Build, sign and digest pin; ecosystem context | `.github/workflows/build-deploy.yml`, `deploy-admin.yml`; `ECOSYSTEM.md` (generated) | [enclii `docs/runbooks/SIGNED_GITOPS_DIGESTS.md`](https://github.com/madfam-org/enclii/blob/main/docs/runbooks/SIGNED_GITOPS_DIGESTS.md); ECOSYSTEM.md source: [enclii `docs/templates/ecosystem/metadata_fabrication.py`](https://github.com/madfam-org/enclii/blob/main/docs/templates/ecosystem/metadata_fabrication.py) |

## Pending work and roadmap

The one current list (priorities P0–P3, owner decision vs engineering, links)
is [ROADMAP.md, «Pending work and roadmap ahead»](./ROADMAP.md#pending-work-and-roadmap-ahead).

## Development Commands

```bash
# Start local infrastructure
make docker-up

# Stop local infrastructure
make docker-down

# Run database migrations
make migrate

# Sync Go workspace
make workspace-sync

# Lint code
make lint

# Format code
make fmt

# Build all services
make build

# Run all services in dev mode
make dev
```

## Contributing

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

Licensed under the GNU Affero General Public License v3.0 (AGPL-3.0). See [LICENSE](LICENSE).

Copyright (c) 2026 MADFAM.

## Capability inventory

[Capability inventory](docs/capability-inventory.json) lists source-reviewed user tasks, entry points and supporting implementation. Coverage is partial.
