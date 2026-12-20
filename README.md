# Eat Together

Eat Together is a private hackathon prototype for synchronized multi-restaurant delivery. A host selects two baskets for a shared meal, compares ordinary delivery with a coordinated later start for the faster kitchen, and opts into the plan if the modeled improvement meets their preferences. Each restaurant remains independently fulfilled.

## Run locally

Requirements: Go 1.27.1 (or a compatible version specified in `backend/go.mod`) and Node.js 24/npm.

```powershell
cd frontend
npm install
npm run build
cd ../backend
go mod download
go run ./cmd/server
```

Visit **http://127.0.0.1:8080**. The Go service serves the compiled React app and the REST API from one origin. For frontend development, run `npm run dev` from `frontend` while Go runs in a separate terminal.

```powershell
cd backend
go test ./...
cd ../frontend
npm run build
```

## Demo walkthrough

1. Discover food with restaurant and dish search, cuisine, vegetarian and quick-delivery filters. The checkout is seeded with Pizza House (25 minutes) and Biryani Kitchen (43 minutes). Choose restaurant cards to replace a basket and adjust quantities in the menu.
2. Compare timings, keeping the default 10-minute maximum arrival gap and 5-minute extra completion wait.
3. Inspect the calculated probability and delivery windows. Read the consent statement and confirm the coordinated delivery.
4. The customer tracking screen counts down automatically and shows each restaurant's order progress. Open **Demo Tools** in the footer to pause the accelerated playback or advance directly to arrival.
5. Start a new meal and repeat, then open Demo Tools to inject a kitchen delay or cancellation. Close the panel to view the updated customer tracking screen. The remaining order continues independently and the event history persists.
6. Start again, replace Biryani Kitchen with Busy Tandoor and compare. The higher-uncertainty fixture should reject coordination.
7. Open **Demo Tools** in the footer to inspect the Go MCP SDK tool names and call count, timing-engine parameters, event journal, and SQLite persistence details. The connection uses a local fixture server.

The redesigned frontend focuses on discovery, two restaurant baskets, arrival preferences and coordinated delivery. A desktop and mobile browser smoke check is available in `frontend/tests/redesign_smoke.py`.

## Private cloud deployment

The root `Dockerfile` packages the React frontend and the Go API into a single image. The server reads the platform-assigned `PORT`, and hosted mode requires an `EAT_DEMO_PASSWORD` secret. An unlisted review link grants access to the UI, images and every API endpoint without prompting for a login. The checkout opens at the review URL and saves access in an HTTP-only cookie, so copying the address preserves the invitation.

Deploy one container instance on a host providing HTTPS. Set `EAT_DEMO_PASSWORD` in its secret environment settings and choose a high-entropy password. For durable simulated sessions, mount a writable volume at `/app/backend/data`, or set `EAT_DATA_DIR` to the volume path. Without a volume, session state may reset when the container is replaced. The app does not require a live Swiggy account or external API credentials.

The review link has the format `/review/<token>`, where the token is the base64url encoding (without padding) of HMAC-SHA256 with `EAT_DEMO_PASSWORD` as its key and `eat-together-review-link` as its message. Rotating the deployment secret revokes existing links and access cookies. Keep the source repository private and share the review link only with authorized reviewers. The competition prohibits public publication without Swiggy approval.

## Architecture

```text
React + TypeScript + Redux Toolkit (Vite)
                  | JSON REST
               Go net/http
                  |
     checkout / authorization / planner
        |           |             |
 Go MCP provider  timing     fulfillment state machine
        |          engine          | durable event log
  in-memory SDK client/server    SQLite (CGO-free driver)
        |
 labeled synthetic catalog
```

The Go backend is the authority for prices, basket validation, accepted plan version, timing computation, confirmation, virtual clock and order states. SQLite persists an owner-scoped session snapshot, immutable plans and sequenced events. The state and corresponding events commit in a single database transaction. Confirmation retries return the existing execution, and duplicate demo commands/release events are guarded by unique IDs and transactional state checks. The frontend polls the status snapshot while tracking.

The engine draws 20,000 correlated lognormal duration scenarios with a deterministic seed. It enumerates later pre-preparation release offsets of 1–20 minutes for the faster order using common random samples. It maximizes the chance of arriving within the requested gap, constrained by the P90 time of the last arrival, the maximum extra wait, a 75% confidence gate and a 5-point improvement gate. It rejects invalid or overly uncertain cases and offers regular delivery. The nominal ETA is fixture data. The uncertainty and correlation are explicit synthetic assumptions.

## Integration boundaries

- Implemented: real Go SDK MCP `tools/list` and `tools/call` over local in-memory transport, using `search_restaurants` and `get_restaurant_menu` fixture tools. No API credentials are required.
- Simulated: pricing, ETA distribution, release scheduling, order confirmation, merchant preparation, delivery and cancellation. The demo performs no real payments or transactions.
- Proposed native integration: Swiggy's existing multi-restaurant checkout, approved probabilistic ETA and merchant/order orchestration services, Kafka-based event publishing and AWS infrastructure. No access to those internal capabilities is assumed.
- If approved remote MCP access becomes available, replace `FoodProvider` with a server-side authorized read-only adapter and preserve the source labeling. Public cart/checkout mutations are excluded.

Sources: [Swiggy MCP access](https://mcp.swiggy.com/builders/docs/operate/access/), [Swiggy food tools](https://mcp.swiggy.com/builders/docs/reference/food/), [Official Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk), [Swiggy engineering on Kafka](https://medium.com/swiggy-bytes/behindthebug-kafka-under-the-water-288c3d05b202), [Swiggy ETA probabilistic framework](https://medium.com/swiggy-bytes/solving-regional-consistency-of-delivery-eta-with-a-deep-probabilistic-framework-8d82d6abdf41).

## Submission status

See `submission/CAMPUS_VALIDATION.md` and `submission/campus-responses.csv` for real campus research. The survey is an outstanding requirement, and no responses have been invented. Keep the prototype and case materials private under the competition's consent and usage rules.

The current draft package includes `submission/Eat_Together_Business_Case_DRAFT.pdf` (five slides), the captioned 104-second `submission/demo/eat-together-demo.mp4`, and `submission/DEMO_SCRIPT.md` for recording a final narrated version using the real campus finding. Run `python submission/build_business_case.py` after editing the CSV to regenerate the draft counts. Review the incident and all counts manually before final submission.

Verification on the development machine: `go test ./...` and `npm run build` pass, and the actual browser walkthrough verifies successful coordination, no-fit, late fallback and reload persistence. The optional `go test -race ./...` could not run because the installed MinGW compiler reports a Windows DLL relocation error.
