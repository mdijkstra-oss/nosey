# nosey: system charts

Charts of the parts of nosey and how they connect. The reasons for the design are in [`architecture/`](architecture/ARCHITECTURE.md). Each section links the file with the details.

The charts show the code as of 2026-12-05. No check compares them with the code, so they can become out of date. The config files are always correct. For example, `backend/.go-arch-lint.yml` and the two `.dependency-cruiser.cjs` files hold the import rules.

Sections 1 and 2 show the whole system. Sections 3 and 4 show the webhook answers and the session states. Sections 5 to 10 show the inside of each part. Sections 11 and 12 show the cloud setup and the deploy.

**Colors, in every chart:**

| Color | Meaning |
|---|---|
| Blue | Code in this repository |
| Grey | A system that we do not own (Webfuse, GitHub, the browser) |
| Green | A Scaleway managed service |
| Yellow | A place where data stays (database, bucket, files) |
| Red | A check or a gate: login, signature, hook, pipeline |

---

## 1. The system

Two kinds of people use nosey. A **participant** opens a page in a Webfuse session. Our extension runs inside that page. An **operator** opens the dashboard and watches what participants do.

```mermaid
flowchart LR
    classDef ours fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef ext fill:#f3f4f6,stroke:#6b7280,color:#111827
    classDef managed fill:#dcfce7,stroke:#16a34a,color:#14532d
    classDef store fill:#fef3c7,stroke:#d97706,color:#78350f
    classDef gate fill:#fee2e2,stroke:#dc2626,color:#7f1d1d

    subgraph WF["Webfuse (surfly.online)"]
        direction TB
        subgraph SES["One session: the participant's proxied tab"]
            CS["Extension: content script<br/>sees clicks, submits, URL changes"]:::ours
            BG["Extension: background<br/>writes key events"]:::ours
        end
        AL["Webfuse audit log<br/>+ webhook sender"]:::ext
    end

    OP(["Operator browser"]):::ext

    subgraph SCW["Scaleway project 'nosey'"]
        GW{{"Gateway (Caddy)<br/>the only public entry"}}:::gate
        subgraph PN["Private network"]
            BE["Backend (Go)"]:::ours
            DB[("PostgreSQL 17<br/>append-only audit log")]:::store
        end
        WB[("Web bucket<br/>built dashboard files")]:::store
    end

    CS -->|"runtime.sendMessage"| BG
    BG -->|"webfuseSession.log(entry)"| AL
    AL ==>|"POST /webhooks/webfuse<br/>signed, retried up to 7 days"| GW
    OP ==>|"basic auth<br/>page files + GET /v1/*"| GW
    GW -->|"private endpoint, plain HTTP<br/>no Authorization header"| BE
    GW -->|"/index.html, /assets/*<br/>over the internet"| WB
    BE -->|"app role: requests<br/>owner role: migration at start"| DB
```

Not in the chart:

- **The extension never calls our backend.** It writes to the Webfuse audit log, and Webfuse delivers each entry to us as a webhook. Webfuse retries a failed delivery for up to 7 days, so the extension has no queue and no backend URL.
- **Only the gateway asks for the login.** The backend has no auth code. The webhook path skips the login, because the HMAC signature is its check.
- **Session start and end do not come from the extension.** Webfuse sends them as webhooks. The backend refuses events for a session that it did not learn about this way.
- **Both host names point to the same gateway.** `nosey.mdijkstra.dev` and `nosey-api.mdijkstra.dev` serve the same routes. Both names existed before the gateway. We kept them, so the Webfuse webhook URL did not change.

Next: [`architecture/ARCHITECTURE.md`](architecture/ARCHITECTURE.md) (Platform context, Security).

---

## 2. The path of one event

The example is a form submit. A navigation takes the same path, but the `navigation` feature makes it in place of `capture` and `classify`.

```mermaid
sequenceDiagram
    autonumber
    participant P as Page
    participant CS as Content script
    participant BG as Background
    participant W as Webfuse
    participant GW as Gateway
    participant WH as Backend: webhook slice
    participant EV as Backend: events slice
    participant DB as PostgreSQL
    participant DS as Backend: dashboard slice
    participant UI as Dashboard

    rect rgb(243, 244, 246)
    Note over W,DB: Before any event: the session must exist
    W->>GW: space.session.started (signed)
    GW->>WH: forward, no login
    WH->>DB: insert session row
    end

    rect rgb(219, 234, 254)
    Note over P,BG: In the participant's tab
    P->>CS: submit event
    CS->>CS: classify, cut URL to origin + path with :id
    CS->>BG: key_event message
    BG->>W: log(event + session_id), one at a time
    end

    rect rgb(254, 243, 199)
    Note over W,DB: Through Webfuse into the audit log
    W->>GW: client_log_added, about 1 s later, gzip + signature
    GW->>WH: forward, no login
    WH->>WH: gunzip, check HMAC, decode envelope
    WH->>EV: record(entry, created_at)
    EV->>EV: check schema, cut URL again, mark sensitive path
    EV->>DB: session lookup, then INSERT audit_events
    WH-->>W: 200, or 503 to ask for a retry
    end

    rect rgb(220, 252, 231)
    Note over DS,UI: Out to the operator
    loop every 1 s per open stream
        DS->>DB: rows with seq above the last seq minus 200
    end
    DS-->>UI: SSE event, id = seq
    UI->>UI: drop a row it already holds
    end
```

Each event has two times:

| Field | Clock | Used for |
|---|---|---|
| `occurred_at` | Webfuse server (`created_at` of the webhook) | Order in the lists, the 24 h and 1 h limits |
| `at` | Participant's browser, at capture | Order and pace of the replay of one session |

Before an address is stored, it is cut to the origin and the path. The query string, the fragment and the user info are removed. Each path segment that looks like an id becomes `:id`. For example, `https://shop.example/user/48213/orders?token=abc#top` becomes `https://shop.example/user/:id/orders`. A path segment looks like an id when it is digits, a UUID, 8 or more hex characters, or 16 or more token characters with a letter and a digit. A token of letters only stays in the path.

The extension does this cut in step 5, so the full address never leaves the page. The backend does the same cut in step 11, for an entry that our extension did not write. The audit log is append-only, so we cannot remove a secret after we store it. The tests of both sides read the same cases from `packages/api/url-cases.json`.

Next: [`architecture/BACKEND.md`](architecture/BACKEND.md) (Events from the audit log), [`architecture/EXTENSION.md`](architecture/EXTENSION.md) (Key events).

---

## 3. What answer Webfuse gets

Webfuse retries every answer that is not `2xx`. After 300 failures, Webfuse disables the webhook. So the backend answers `200` when a retry cannot help, and a non-`2xx` only when a retry can help.

```mermaid
flowchart TD
    classDef ok fill:#dcfce7,stroke:#16a34a,color:#14532d
    classDef retry fill:#fef3c7,stroke:#d97706,color:#78350f
    classDef bad fill:#fee2e2,stroke:#dc2626,color:#7f1d1d
    classDef step fill:#dbeafe,stroke:#2563eb,color:#1e3a8a

    IN["POST /webhooks/webfuse"]:::step --> GZ{"gzip valid, plain<br/>body under 1 MB?"}
    GZ -->|no| R400["400"]:::bad
    GZ -->|yes| SIG{"HMAC-SHA256 hex<br/>over the plain body?"}
    SIG -->|no| R401["401<br/>Webfuse retries, so a fixed<br/>secret still gets these"]:::bad
    SIG -->|yes| JS{"JSON envelope?"}
    JS -->|no| D1["200 + warning, dropped"]:::ok
    JS -->|yes| CAT{"webhook type<br/>(envelope field category)"}
    CAT -->|"any other type"| D2["200, ignored"]:::ok
    CAT -->|"space.session.started<br/>space.session.ended"| SEQ{"sequence_id<br/>seen before?"}
    SEQ -->|yes| D3["200, no change"]:::ok
    SEQ -->|no| D4["200, session row written"]:::ok
    CAT -->|"space.session.client_log_added<br/>(a key event)"| REC{"events slice<br/>record result"}
    REC -->|stored, or repeat id| D5["200"]:::ok
    REC -->|"breaks a rule"| D6["200 + warning, dropped<br/>(the warning names field + rule, never the value)"]:::ok
    REC -->|"unknown session"| AGE{"created_at<br/>under 1 h old?"}
    AGE -->|yes| R503["503: retry later<br/>(the started webhook may come late)"]:::retry
    AGE -->|no| D7["200 + warning, dropped"]:::ok
    REC -->|"database error"| R500["500"]:::bad
```

Accepted risks (`architecture/BACKEND.md`, Events from the audit log):

- An entry that breaks a rule is gone. The warning in the log is its only trace.
- An entry with a made-up session id gets `503` on each try for one hour. Many such entries can bring the webhook to the 300-failure limit. Webfuse then stops all deliveries.

---

## 4. When a session can be replayed

The dashboard shows a status for each session. The replay player opens only a session that is not `live`, because a live session still gets events.

```mermaid
stateDiagram-v2
    direction LR
    state "live" as Live
    state "ended" as Ended
    state "stale" as Stale

    [*] --> Live: space.session.started
    Live --> Ended: space.session.ended
    Live --> Stale: 24 h after start, no end arrived
    Ended --> [*]
    Stale --> [*]

    note right of Stale
        Calculated at each read with the database clock.
        No row changes, so the live stream sends nothing.
        The dashboard sees it at the next session load.
    end note
```

The backend takes events for a session until 24 hours after its start. This includes an ended session, because a retried delivery can arrive after the end.

Next: [`architecture/BACKEND.md`](architecture/BACKEND.md) (`GET /v1/sessions`), [`architecture/WEB.md`](architecture/WEB.md) (Replay).

---

## 5. The contracts between the parts

The folder layout is in [`README.md`](README.md) (Repository). This chart shows the files that more than one part uses.

```mermaid
flowchart LR
    classDef ours fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef gen fill:#fef3c7,stroke:#d97706,color:#78350f

    GO["Go wire types<br/>backend/internal/..."]:::ours
    OAS[["backend/openapi.json"]]:::gen
    DTS[["packages/api/openapi.d.ts<br/>@nosey/api, types only"]]:::gen
    WEBdir["web/"]:::ours
    EXTdir["extension/"]:::ours
    CASES[["packages/api/url-cases.json<br/>address in, address out"]]:::gen
    GOT["backend tests<br/>TestRedact"]:::ours
    EXTT["extension tests<br/>url.test.ts"]:::ours

    GO -->|"Huma, make api"| OAS
    OAS -->|"openapi-typescript"| DTS
    DTS -->|"dashboard API types"| WEBdir
    DTS -->|"KeyEvent type"| EXTdir
    CASES -.->|"read by"| GOT
    CASES -.->|"read by"| EXTT
```

To change the wire format, change the Go type first. Then run `make api` and commit both generated files. A hand edit of `openapi.json` or `openapi.d.ts` fails `TestOpenAPIDocumentIsCommitted` or the `git diff --exit-code` step of the checks.

The Webfuse webhook envelope is not in the contract. Webfuse owns that schema, so its Go types stay in the webhook slice. A third shared package, `packages/eslint-rules`, holds the lint rule for the Given/When/Then test layout.

Next: [`architecture/ARCHITECTURE.md`](architecture/ARCHITECTURE.md) (Wire contract between Go and TypeScript).

---

## 6. Inside the backend

Each feature is one package (a "slice") under `internal/`. A slice does not import another slice. `cmd/server` builds the slices and connects them.

```mermaid
flowchart TB
    classDef root fill:#e0e7ff,stroke:#4338ca,color:#312e81
    classDef slice fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef shared fill:#f3f4f6,stroke:#6b7280,color:#111827
    classDef store fill:#fef3c7,stroke:#d97706,color:#78350f

    MAIN["cmd/server<br/>config, migrate, wire slices, router, graceful stop"]:::root

    subgraph Slices["Slices: each has Register(huma.API)"]
        H["health<br/>GET /healthz"]:::slice
        WH["webhook<br/>POST /webhooks/webfuse<br/>signature, envelope, sessions"]:::slice
        EV["events<br/>entry rules, URL cut,<br/>sensitive mark, insert"]:::slice
        DA["dashboard<br/>GET /v1/sessions, /v1/events,<br/>/v1/events/facets, /v1/events/stream"]:::slice
    end

    subgraph SharedPkgs["Shared packages"]
        EVT["event<br/>the one Event type"]:::shared
        WT["wiretime<br/>RFC 3339 UTC ms"]:::shared
    end

    subgraph Start["Start-up only"]
        MIG["migrations<br/>goose SQL + grants.sql"]:::shared
        PG["postgres<br/>pool with retry"]:::shared
    end

    DB[("PostgreSQL")]:::store

    MAIN --> H & WH & EV & DA
    MAIN --> MIG & PG
    MIG --> PG
    MAIN -.->|"injects recordEvents()<br/>as webhook.RecordFunc"| WH
    WH -.->|"calls at run time,<br/>no import"| EV
    EV --> EVT
    DA --> EVT
    DA --> WT
    EVT --> WT
    MIG -->|"owner role"| DB
    WH & EV & DA -->|"app role pool"| DB
```

The dashed lines show how one slice uses another. The webhook slice needs the event rules, but it cannot import `events`. So the webhook slice declares a function type, `RecordFunc`. `cmd/server/events.go` gives it a function that calls `events` and maps the errors. Use the same method when a new slice needs another slice.

Each slice has its SQL in `store.go` and its Huma routes in `handler.go`. Tests replace the store through `export_test.go`, so the production build does not contain that code.

Next: [`architecture/BACKEND.md`](architecture/BACKEND.md) (Layout, Live updates).

---

## 7. The database

```mermaid
erDiagram
    sessions ||--o{ audit_events : "has"

    sessions {
        text session_id PK "from Webfuse"
        text space_id
        timestamptz started_at
        timestamptz ended_at "null until the ended webhook"
        bigint seq UK "insert order, page cursor"
        bigint change_seq UK "new value on each end, for the stream"
    }

    audit_events {
        uuid id PK
        bigint seq UK "insert order, page and stream cursor"
        text session_id FK
        uuid client_event_id "UNIQUE with session_id, stops repeats"
        text kind "navigation or form_submitted"
        timestamptz occurred_at "Webfuse created_at"
        timestamptz received_at
        text host
        text path "equals path_pattern, ids are :id"
        text path_pattern
        boolean is_sensitive
        jsonb payload "the event, incl. browser time at"
    }

    webhook_deliveries {
        text sequence_id PK "dedupe of session webhooks"
        timestamptz received_at
    }
```

The log is append-only because of two database roles. At start, the backend runs the migration as the owner. Then it serves all requests as the app role:

| | `sessions` | `audit_events` | `webhook_deliveries` |
|---|---|---|---|
| `nosey_owner` | owns it | owns it | owns it |
| `nosey_app` | `SELECT`, `INSERT`, `UPDATE` of `ended_at` and `change_seq` only | `SELECT`, `INSERT` | `SELECT`, `INSERT` |

The grants are in `backend/internal/migrations/grants.sql`. The backend runs them at every start, so a changed grant goes back to the file version. Known gap: the backend container also has the owner password (README, Decisions to discuss).

Each cursor in the API is a `seq` (keyset pagination, no `OFFSET`). `seq` gives the order of arrival, not the order of capture.

Next: [`architecture/BACKEND.md`](architecture/BACKEND.md) (Database schema, Query rules), [`architecture/INFRA.md`](architecture/INFRA.md) (Database migrations).

---

## 8. Inside the dashboard (web)

The page owns the filters. Each feature gets them as props and sends messages back. A feature does not import another feature, so the page connects them with callbacks.

```mermaid
flowchart TB
    classDef root fill:#e0e7ff,stroke:#4338ca,color:#312e81
    classDef elm fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef plain fill:#ecfeff,stroke:#0891b2,color:#164e63
    classDef shared fill:#f3f4f6,stroke:#6b7280,color:#111827
    classDef gate fill:#fee2e2,stroke:#dc2626,color:#7f1d1d

    URL[("page URL<br/>filters + replay=id")]:::shared
    APP["src/app<br/>App.vue + useApp<br/>filters, replay on/off"]:::root

    subgraph Features["src/features"]
        EVS["events<br/>log list, owns the SSE stream"]:::elm
        FAC["facets<br/>counts per value"]:::plain
        SES["sessions<br/>sessions panel"]:::plain
        REP["replay<br/>player and timeline"]:::elm
    end

    subgraph SharedW["src/shared"]
        API{{"api<br/>the only code that calls the backend"}}:::gate
        ELM["elm<br/>store for app, events, replay"]:::shared
        UI["ui<br/>rows, format, theme"]:::shared
    end

    URL <-->|"pushState / popstate"| APP
    APP -->|"filters"| FAC
    APP -->|"filters"| EVS
    APP -->|"start / exit"| REP
    EVS -.->|"hook: event arrived"| FAC
    EVS -.->|"hook: session change,<br/>stream opened"| SES
    SES --> API
    FAC --> API
    EVS --> API
    REP --> API
```

The dark blue features use the Elm-style store (`model.ts`, `msg.ts`, pure `update.ts`). The light blue features are plain composables. Use the store only when a message has a different result in a different state. A lint rule stops `update.ts` from using Vue, the network or timers.

How the list and the live stream connect, with no missing events:

```mermaid
sequenceDiagram
    participant UI as events feature
    participant BE as Backend
    UI->>BE: GET /v1/events?filters (newest page)
    BE-->>UI: items, head_cursor, next_cursor
    UI->>BE: GET /v1/events/stream?filters&after=head_cursor
    BE-->>UI: SSE events and session changes
    Note over UI: Skip a row whose id is in the list,<br/>or whose seq is below next_cursor
    UI->>BE: GET /v1/sessions (again at each stream open)
    Note over UI: A filter change closes the stream<br/>and starts again from the first page
```

Next: [`architecture/WEB.md`](architecture/WEB.md) (Data flow, Slice state, Replay).

---

## 9. Inside the extension

The extension has three parts: a content script in each tab, one background for the session, and a popup. The popup is the live view. It shows a count for each kind of activity (click, input, change, focus, submit, navigation) and the last event. Only two kinds go to the audit log: `form_submitted` and `navigation`.

```mermaid
flowchart LR
    classDef ours fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef shared fill:#f3f4f6,stroke:#6b7280,color:#111827
    classDef ext fill:#f3f4f6,stroke:#6b7280,color:#111827,stroke-dasharray:4 3
    classDef keep fill:#fef3c7,stroke:#d97706,color:#78350f

    DOM(["Page DOM"]):::ext

    subgraph Content["content.ts (one per tab, top frame only, one page load)"]
        CAP["capture<br/>click, input, change,<br/>focus, submit"]:::ours
        NAV["navigation<br/>Navigation API, or 500 ms poll,<br/>+ pageshow from bfcache"]:::ours
        CLS["classify<br/>keeps submit only"]:::ours
        URLR["shared/url<br/>origin + path, :id"]:::shared
    end

    subgraph Background["background.ts (service worker, one per session)"]
        TAL["activity tally<br/>count per kind + last event"]:::keep
        RECO["record<br/>adds session_id,<br/>one write at a time"]:::ours
    end

    subgraph Popup["popup.ts (frame of the session UI)"]
        VIEW["activity view"]:::ours
    end

    WFL(["browser.webfuseSession.log"]):::ext

    DOM --> CAP & NAV
    CAP -->|"activity message"| TAL
    NAV -->|"activity message"| TAL
    CAP --> CLS
    CLS --> URLR
    NAV --> URLR
    URLR -->|"key_event message"| RECO
    RECO --> WFL
    TAL -->|"activity_changed after each event"| VIEW
    VIEW -.->|"activity_state at open"| TAL
```

The background keeps the counts, not the content script or the popup. A content script ends at each page load, and Webfuse does not promise that the popup stays alive. The background opens the popup at session start in the lower right corner, and a click outside it does not close it.

Known limits ([`architecture/EXTENSION.md`](architecture/EXTENSION.md)):

- The extension does not see a submit in an iframe or a shadow root. It also does not see a form that `form.submit()` or `fetch` sends.
- A change of the fragment only is not a navigation. So the extension does not capture routes in hash-routed apps (`/#/cart`).
- A deploy does not reach open sessions. Start a new session to get the new version.
- When `log()` fails (for example, when the Audit Log App is off), the background drops the event and writes a console warning.
- If the background restarts during a session, the popup counts start at 0 again. The audit log is not affected.

---

## 10. The gateway, route by route

```mermaid
flowchart TD
    classDef gate fill:#fee2e2,stroke:#dc2626,color:#7f1d1d
    classDef be fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef web fill:#fef3c7,stroke:#d97706,color:#78350f
    classDef plain fill:#f3f4f6,stroke:#6b7280,color:#111827

    REQ(["Request on either host"]):::plain --> HZ{"/healthz ?"}
    HZ -->|yes| OK["200 from Caddy"]:::plain
    HZ -->|no| WHK{"POST and raw URI is exactly<br/>/webhooks/webfuse ?"}
    WHK -->|yes| BE1["backend<br/>(signature is the check)"]:::be
    WHK -->|no| AUTH{"basic auth valid?"}:::gate
    AUTH -->|no| U401["401 + WWW-Authenticate"]:::gate
    AUTH -->|yes| V1{"path /v1/* ?"}
    V1 -->|"GET or HEAD"| BE2["backend"]:::be
    V1 -->|"other method"| M405["405"]:::plain
    V1 -->|no| AS{"path /assets/* ?"}
    AS -->|yes| B1["web bucket, unchanged<br/>Cache-Control immutable"]:::web
    AS -->|no| B2["web bucket, rewritten to /index.html<br/>Cache-Control no-cache"]:::web
```

The gateway sets HSTS and `nosniff` on every answer, also on error answers. The dashboard files also get the CSP and `Referrer-Policy`. Before it forwards, the gateway removes the `Authorization` header, so the backend never sees the password. `gateway/scripts/test.sh` checks each branch of this chart against stub upstreams.

The webhook match uses the raw URI. So another spelling of the path (letter case, `//`, `%2F`) gets the login, not the backend.

Next: [`architecture/GATEWAY.md`](architecture/GATEWAY.md).

---

## 11. Production on Scaleway, and who sets what

OpenTofu in `infra/` creates the resources below. It runs on the operator's machine (`make plan`, `make apply`), not in CI.

```mermaid
flowchart TB
    classDef ours fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef managed fill:#dcfce7,stroke:#16a34a,color:#14532d
    classDef store fill:#fef3c7,stroke:#d97706,color:#78350f
    classDef ext fill:#f3f4f6,stroke:#6b7280,color:#111827
    classDef gate fill:#fee2e2,stroke:#dc2626,color:#7f1d1d

    TOFU["OpenTofu (local)<br/>infra/ + infra/.env"]:::ours

    subgraph MainProj["Scaleway project 'Personal CV' (shared)"]
        DNS["DNS zone mdijkstra.dev<br/>CNAME nosey, nosey-api"]:::managed
        STATE[("nosey-tfstate bucket<br/>OpenTofu state = a secret")]:::store
    end

    subgraph NoseyProj["Scaleway project 'nosey', region nl-ams"]
        REG["Container registry<br/>nosey-backend, nosey-gateway images"]:::managed
        subgraph NS["Container namespace"]
            GWc["gateway container<br/>public, HTTPS only, 1-2 instances"]:::gate
            BEc["backend container<br/>private endpoint only, 1-2 instances"]:::ours
        end
        subgraph VPC["VPC private network"]
            RDB[("PostgreSQL 17, db-dev-s<br/>no public endpoint")]:::store
        end
        BKT[("web bucket<br/>website endpoint")]:::store
        CI["IAM app nosey-ci<br/>API key for CI"]:::managed
    end

    subgraph GH["GitHub"]
        ENV["Environment 'production'<br/>tag v* only"]:::ext
    end

    WFS["Webfuse Space<br/>webhook + Audit Log App"]:::ext

    TOFU --> MainProj & NoseyProj
    TOFU -->|"variables + secrets:<br/>SCW keys, WEBFUSE_SPACE_KEY, ids"| ENV
    TOFU -->|"secret env vars:<br/>DATABASE_URL, DATABASE_OWNER_URL,<br/>WEBFUSE_WEBHOOK_SECRET"| BEc
    TOFU -->|"secret env var:<br/>GATEWAY_BASIC_AUTH_HASH"| GWc
    DNS --> GWc
    GWc --> BEc
    BEc --> RDB
    GWc --> BKT
    TOFU -.->|"make webhook, make audit-log<br/>(scripts in infra/, not OpenTofu)"| WFS
```

Each value has one place where it is stored. A value has the same name in GitHub, in Scaleway and in each `.env` file. Only the OpenTofu variable uses the lower-case name. Each part's `.env.example` lists its names.

To run the same stack locally, use `infra/local/compose.yaml` with the profile `stack`. It runs Postgres, the backend, a file server in place of the bucket, and the gateway on port 8380.

Next: [`architecture/INFRA.md`](architecture/INFRA.md), [`infra/README.md`](infra/README.md) (First deploy order).

---

## 12. From a commit to production

```mermaid
flowchart LR
    classDef dev fill:#dbeafe,stroke:#2563eb,color:#1e3a8a
    classDef gate fill:#fee2e2,stroke:#dc2626,color:#7f1d1d
    classDef target fill:#dcfce7,stroke:#16a34a,color:#14532d
    classDef ext fill:#f3f4f6,stroke:#6b7280,color:#111827

    C["git commit"]:::dev --> PC{{"pre-commit<br/>gitleaks"}}:::gate
    PC --> P["git push"]:::dev
    P --> PP{{"pre-push<br/>scripts/check.sh<br/>changed parts only"}}:::gate
    PP --> MAIN[("origin/main<br/>deploys nothing")]:::ext
    MAIN --> T["git tag v1.2.3<br/>git push origin v1.2.3"]:::dev

    subgraph WFLOW["deploy.yml (the only workflow)"]
        CHK{{"8 check jobs, all parts:<br/>secrets, links, workflows,<br/>backend, web, extension,<br/>gateway, infra"}}:::gate
        CHK --> DB1["deploy-backend"]:::dev
        CHK --> DG1["deploy-gateway"]:::dev
        CHK --> DW1["deploy-web"]:::dev
        CHK --> DE1["deploy-extension"]:::dev
    end

    T --> CHK
    DB1 --> TB["backend container<br/>new image"]:::target
    DG1 --> TG["gateway container<br/>new image"]:::target
    DW1 --> TW["web bucket<br/>new files"]:::target
    DE1 --> TE["Webfuse extension<br/>new sessions only"]:::ext
```

- One person works on this repository. So there are no pull requests, no branch protection and no workflow on a push. The pre-push hook is the gate. Run `make hooks` once after a clone.
- `git push --no-verify` skips the hook. So the tag workflow runs all checks again before it deploys.
- `AGENTS.md` lists the rules of the repository, and for each rule the check that enforces it. Read it before your first change.
- A tag does not deploy a change to `infra/`. Apply it with `make plan` and `make apply`.

Next: [`AGENTS.md`](AGENTS.md) (Enforcement tiers), [`architecture/ARCHITECTURE.md`](architecture/ARCHITECTURE.md) (Checks and deploy).

---

## Where to start for a common change

| I want to… | Start in | Then |
|---|---|---|
| Add a field to an event | the Go type in `backend/internal/event` | `make api`, then use the new type in `extension/` and `web/` |
| Add a new event kind | `backend/internal/event` and a new migration for the `kind` CHECK | `TestEveryKindEnumMatchesTheDatabaseCheck` fails until both match |
| Change which paths are sensitive | `backend_sensitive_paths` in `infra/variables.tf` (default) or `infra/terraform.tfvars` | `make apply`. No extension deploy |
| Add a dashboard endpoint | the `dashboard` slice (`handler.go`, `store.go`) | `make api`, then `web/src/shared/api/client.ts` |
| Add a dashboard panel | a new folder in `web/src/features/` | connect it in `web/src/app/App.vue` |
| Change a route or a header at the edge | `gateway/Caddyfile` | add the case to `gateway/scripts/test.sh` |
| Change the URL cut | `packages/api/url-cases.json` first | then `backend/internal/events/url.go` and `extension/src/shared/url.ts` |

The open trade-offs and accepted risks are in [`README.md`](README.md) (Decisions to discuss).
