# AGENTS.md

## Project Design Philosophy

DEEIX Chat is an enterprise AI platform for long-term, stable, unified use of multiple model providers, tools, files, billing, identity, and operations. Treat the product as an operational workspace, not a demo surface.

The guiding philosophy is:

- Lightweight, not thin: keep the basic deployment small, but preserve real production capabilities.
- Restrained, not underpowered: prefer quiet, direct workflows over decorative complexity; add capability where it reduces operational cost or user uncertainty.
- Open, but orderly: support many providers, tools, stores, and extractors through explicit boundaries instead of scattered special cases.
- Backend-governed truth: authorization, billing, model routing, provider behavior, file processing, and request governance belong on the backend.
- Observable by default: request IDs, structured logs, audit logs, Swagger, trace hooks, and process traces are part of the product contract.
- Clear facts over convenience state: financial records, audit logs, system events, file objects, and vector data remain separate sources of truth.

When choosing between two implementations, prefer the one that keeps the product easier to reason about during production operation.

## Repository Shape

- `frontend/`: Next.js 16, React 19, TypeScript, Tailwind CSS, Shadcn/UI, Radix/Base UI, lucide-react, Streamdown, KaTeX, Mermaid, Recharts.
- `backend/`: Go 1.26 API service using Gin, Gorm, Swagger, OpenTelemetry, PostgreSQL/SQLite, Redis/memory cache, and S3-compatible storage.
- `docker/`: optional local services for document extraction, OCR, and related runtime dependencies.
- Root Docker Compose files provide SQLite/lightweight, external dependency, and full PostgreSQL + Redis deployment modes.

## Architecture Boundaries

Backend startup flows through `cmd -> internal/cli -> internal/app`.

Backend request flow should stay:

```text
transport/http -> application -> repository interfaces -> infra implementations
```

Keep these boundaries intact:

- HTTP handlers parse requests, read auth context, and map responses; they do not own business logic.
- Application services orchestrate use cases and transactions; they do not depend directly on Gorm, Redis, Docker, or provider SDK details.
- Repository interfaces live in `backend/internal/repository`; concrete persistence implementations live under `backend/internal/infra/persistence`.
- Cross-cutting infrastructure such as storage, tracing, provider clients, extraction, and caches stays under backend infrastructure boundaries.
- Standard HTTP responses use `errorMsg + data` via `backend/internal/shared/response`; do not introduce alternate envelopes.
- User data access must be scoped by authenticated user context unless an admin-only path explicitly requires broader access.
- Generated Swagger files are part of the API contract. Regenerate them after route, DTO, or annotation changes.

Frontend route files should remain thin. Put real UI logic under `frontend/features/*`, shared cross-domain code under `frontend/shared/*`, and base UI under existing component conventions.

## Frontend Product Guidance

DEEIX Chat is a dense work application. Keep the UI calm, scannable, and efficient.

- Prefer existing Dialog, Sheet, Table, Form, Tabs, Switch, and related local patterns before introducing new UI structure.
- Use `lucide-react` icons where appropriate.
- Keep admin and user workflows clear but separate; do not let business components tunnel across domains.
- Keep API access inside `shared/api` or feature-level API modules.
- Do not hard-code provider-private model behavior in the frontend.
- Treat model capability JSON, user settings, and backend parameter policy as the source of request governance.
- Render files, MCP tools, native tools, process traces, thinking traces, and tool traces from backend structured state.
- Avoid ornamental layouts for operational pages; prioritize comparison, repeated action, and predictable navigation.

## Backend Product Guidance

- Keep model routing, official native tool support, billing, file/RAG behavior, security policy, and audit behavior backend-owned.
- Keep provider differences behind adapters and capability metadata.
- Do not add compatibility helpers or historical fields without a current product need.
- Prefer direct refactors while the project is early, but keep changes scoped to the behavior being modified.
- Use structured errors and existing response helpers.
- Preserve production safety checks for secrets, CORS, public URLs, encryption keys, auth, storage, and payment webhooks.

## Development Commands

Backend:

```bash
cd backend
go test ./...
```

Useful backend targets:

```bash
cd backend
make run
make build
make fmt
make swagger
```

Frontend:

```bash
cd frontend
pnpm install
pnpm lint
pnpm build
```

For local development, copy an example config to `config.yaml` at the repository root. SQLite + memory cache can be used for low-dependency local work; PostgreSQL + Redis is the production-like path.

## Change Discipline

- Keep changes focused; avoid unrelated refactors.
- Follow existing naming, layout, and layering before inventing abstractions.
- Add or update tests for behavior changes, shared logic, security-sensitive paths, billing, auth, routing, and file-processing behavior.
- Update documentation when user-facing behavior, deployment steps, API contracts, configuration, or operational assumptions change.
- Do not commit secrets, `.env` files, local storage data, caches, build outputs, or generated artifacts unless the project explicitly requires them.
- Commit subjects use `type: subject`; allowed types are `build`, `chore`, `ci`, `docs`, `feat`, `fix`, `perf`, `refactor`, `revert`, `style`, and `test`.

## References

- Root overview: `README.md` and `README.zh-CN.md`
- Contribution rules: `CONTRIBUTING.md`
- Backend details: `backend/README.md`
- Frontend details: `frontend/README.md`
- Swagger docs: `backend/docs/README.md`
