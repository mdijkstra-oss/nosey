# Infra architecture

OpenTofu in `/infra`, Scaleway region `nl-ams`, zone `nl-ams-1`. The layout follows the homepage infra (`mdijkstra-oss/homepage.infra`), so both repositories work the same way.

## Scaleway project

nosey gets its own Scaleway project, `nosey`, separate from the main project ("Personal CV"). Two things stay in the main project: the state bucket and the DNS zone.

- Reason: Scaleway IAM scopes Container Registry and Serverless Containers to a project, not to a namespace or a container. The homepage README states this limit. In a separate project, the nosey CI key cannot push, change or delete homepage images or containers. The homepage plan names this case as the trigger for a dedicated project: a second registry namespace that its CI must not reach.
- An API key reaches Object Storage in its default project only (homepage infra, commit `ebe80d0`). The local `scw` key defaults to the main project, so the state bucket `nosey-tfstate` lives there. Then the `Makefile` needs no second `scw` profile.
- The DNS zone `mdijkstra.dev` lives in the main project. The local organization key writes the nosey records there.
- OpenTofu creates the project (`scaleway_account_project`). Every other nosey resource sets `project_id` to that project explicitly.
- The provider block sets `region = "nl-ams"` and `zone = "nl-ams-1"`. The local `scw` profile defaults to `fr-par`, so nothing may rely on the profile defaults.
- The organization requires an expiry date on every API key. The `nosey-ci` key sets `expires_at` from `var.api_key_expires_at`, as in the homepage infra.

## Resources

| Resource | Name | Settings |
|---|---|---|
| Project | `nosey` | |
| Container namespace | `nosey-prod` | |
| Container | `nosey-prod-backend` | port 8080, `min_scale` 1, `max_scale` 2, public, `private_network_id`, health check `/healthz`, default timeout |
| Container | `nosey-prod-web` | port 8080, `min_scale` 1, `max_scale` 2, public, health check `/healthz`, default timeout |
| Registry namespace | `nosey-mdijkstra` | private. Images `nosey-backend`, `nosey-web`. The name is global across Scaleway, so it carries the owner's name |
| VPC and private network | `nosey-prod` | backend container and database |
| Database instance | `nosey-prod` | `PostgreSQL-17`, `db-dev-s`, no HA, private network only (no public endpoint), smallest volume the provider accepts |
| Database | `nosey` | `scaleway_rdb_database` |
| Database users | `nosey_owner`, `nosey_app` | `scaleway_rdb_user`, not admin |
| Database privileges | owner: `all`. app: `readonly` | see Database privileges |
| IAM application, policy, key | `nosey-ci` | `ContainerRegistryFullAccess` and `ContainersFullAccess` on the `nosey` project only. `default_project_id` = `nosey` |
| Random passwords | owner, app, basic auth | `random_password` |
| DNS records | `nosey`, `nosey-api` | CNAME, `ttl = 60` |
| Container domains | `nosey.mdijkstra.dev`, `nosey-api.mdijkstra.dev` | |
| GitHub Environment | `production` | see CI/CD |

Price: `db-dev-s` is €0.0136 per hour in `nl-ams-1` (Scaleway public catalog), about €10 per month. Storage and the two containers with `min_scale` 1 are extra.

### Container environment

| Container | `environment_variables` | `secret_environment_variables` |
|---|---|---|
| backend | `PORT`, `BACKEND_CORS_ORIGIN`, `BACKEND_SENSITIVE_PATHS` | `DATABASE_URL`, `DATABASE_OWNER_URL`, `WEBFUSE_WEBHOOK_SECRET`, `BACKEND_BASIC_AUTH_USER`, `BACKEND_BASIC_AUTH_PASSWORD` |
| web | `PORT`, `BACKEND_PUBLIC_URL` | none |

### Notes

- Containers connect to the private network with `private_network_id` on `scaleway_container` (provider docs, `docs/resources/container.md`, "VPC integration").
- The container `timeout` defaults to 300 seconds. It also cuts SSE streams. Both containers keep the default on purpose. Scaleway accepts 10 seconds to 60 minutes. The browser reconnects by itself, so the user sees at most a few seconds of delay. The web container's timeout must not be lower than the backend's, because Caddy sits in the same request path.
- Backend `min_scale` must be 1 or more. Scale to zero would stop the `LISTEN` connection.
- Docker images are built for `linux/amd64`. A Mac builds `arm64` by default, so every build passes `--platform linux/amd64`.

## Database privileges

Scaleway docs: users created after the instance have no permissions by default, and `GRANT CONNECT` is not allowed on managed databases. So each user needs a `scaleway_rdb_privilege`.

- `nosey_owner`: `permission = "all"` on `nosey`. It creates the tables, so it owns them.
- `nosey_app`: `permission = "readonly"`, created before the tables exist, with `lifecycle { ignore_changes = [permission] }`. It gives the connect right.
- Scaleway applies a privilege only to the objects that exist at that time. A later `make apply` can apply it again to the new tables. `ignore_changes` stops that for `nosey_app`.
- The table grants come from the migration SQL, which runs at every start (`BACKEND.md`, Database schema). It first revokes everything from `nosey_app`, then grants. A drift is therefore reset at the next start.

### Connection strings

- Passwords: `random_password`, length 32, `override_special = "-_."`, `min_special = 1`, `min_upper`, `min_lower`, `min_numeric` 1 each. Scaleway needs a special character, and these three are safe in a URL. OpenTofu also applies `urlencode()` when it builds the URL.
- Format: `postgres://<user>:<password>@<private endpoint ip>:<port>/nosey?sslmode=require`.

## Database migrations

- The schema is embedded SQL in the backend: goose migrations (`github.com/pressly/goose/v3`, history in the `goose_db_version` table) and `grants.sql`. goose applies only the migrations that are not applied yet. The grants run on every start.
- At start, the backend opens one connection as the owner role (`DATABASE_OWNER_URL`), takes an advisory lock, runs the migrations and the grants, and closes the connection. All requests then use the app role (`DATABASE_URL`). Details: `BACKEND.md`, Migration at start.
- The backend reaches the database over the private network. No public database endpoint exists.

### Known trade-off: the owner password is in the backend container

The container holds the owner role's password in its environment, so it can run the migration at start. Postgres gives the owner of a table every privilege, whatever the grants say.

- What holds: every request path uses the app role. No HTTP request can update or delete an audit row.
- What does not hold: an attacker who takes control of the container can read `DATABASE_OWNER_URL` and delete audit rows. The append-only rule is therefore not a hard guarantee against a compromised backend.
- Why we accept it: the schema changes rarely, and one container with a start-up migration is much simpler for this assignment.
- Production fix: run the migration as a separate job that alone holds the owner password, for example a Serverless Job on the private network. The backend container then holds only `DATABASE_URL`.

This trade-off is listed in `README.md` under "Decisions to discuss".

## Local database

`infra/local/` is the local stand-in for the Scaleway database. `compose.yaml` starts `postgres:17`. `initdb/01-roles.sql` creates the users `nosey_owner` and `nosey_app` and the databases `nosey` and `nosey_test`, as `database.tf` does in production. The backend migration then creates the tables and grants, the same as in production. Backend CI runs the same SQL files with `psql`.

## Domains

The DNS zone `mdijkstra.dev` is served by Scaleway Domains and DNS (nameservers `ns0.dom.scw.cloud`, `ns1.dom.scw.cloud`). It lives in the main project and is not declared in OpenTofu. nosey adds its own records to that zone. It does not change the zone or the homepage records.

| Host | Points to |
|---|---|
| `nosey.mdijkstra.dev` | web container |
| `nosey-api.mdijkstra.dev` | backend container |

- Each host is one `scaleway_domain_record` (CNAME to the container endpoint, with the trailing dot) and one `scaleway_container_domain`. `scaleway_domain_record` finds the zone by name, so it works across projects.
- Never add a `nosey*` record to the homepage infra. Two states that own one record overwrite each other.
- The zone name is one variable with a validation rule. `scaleway_domain_record` creates a zone if `dns_zone` names one that does not exist, so a typo makes a new, useless zone and no error.
- Every nosey record has `ttl = 60`. A changed record then reaches resolvers within a minute.
- The zone's negative cache time is 3600 seconds (SOA minimum). A lookup of a name before its record exists is cached as "does not exist" for up to one hour. Do not resolve `nosey.mdijkstra.dev` or `nosey-api.mdijkstra.dev` before `make apply` has created the records.
- A `scaleway_container_domain` makes Scaleway issue and renew the TLS certificate. The HTTP-01 check needs the CNAME in public DNS first, so each domain binding `depends_on` its record (same as the homepage `domains.tf`).
- `BACKEND_PUBLIC_URL` is `https://nosey-api.mdijkstra.dev`.

## State

- S3 backend on Scaleway Object Storage: bucket `nosey-tfstate` in the main project, region `nl-ams`, key `nosey/terraform.tfstate`, `use_lockfile = true`. Same backend settings as the homepage `versions.tf`.
- OpenTofu state encryption with the `pbkdf2` key provider. The passphrase is `TF_VAR_state_passphrase` in `infra/.env` (gitignored). The `Makefile` exports it.
- A lost passphrase means a lost state. Keep a copy of the passphrase in a password manager.

## Apply

- OpenTofu runs locally through a `Makefile`, as in the homepage infra: `make plan`, `make apply`, `make get KEY=<output>`. The S3 credentials come from the local `scw` profile.
- The `Makefile` exports `GITHUB_TOKEN := $(shell gh auth token)`. The `integrations/github` provider uses it with `owner = "mdijkstra-oss"`.
- CI does not run `tofu apply`. CI on `infra/` runs `tofu fmt -check`, `tofu init -backend=false` and `tofu validate`.
- Two variables decide if the containers exist: `backend_image_tag` and `web_image_tag`. Empty means `count = 0`: no container, no DNS record, no domain. This is the same switch as the homepage `*_release` variables.
- The containers set `lifecycle { ignore_changes = [image] }`. The tag variable only sets the first image. After that, CI owns the image.

## Values

| Source | Values |
|---|---|
| `infra/.env` (gitignored), exported as `TF_VAR_*` | `state_passphrase`, `webfuse_space_key`, `webfuse_webhook_secret` |
| `infra/terraform.tfvars` (committed, no secrets) | `organization_id`, `api_key_expires_at`, `webfuse_space_id`, `webfuse_extension_id`, `backend_image_tag`, `web_image_tag`, `backend_cors_origin` |
| OpenTofu creates | project, passwords, `DATABASE_URL`, `DATABASE_OWNER_URL`, basic auth credentials, CI key |

The basic auth password is read with `make get KEY=basic_auth_password`.

## CI/CD (GitHub Actions)

The repository becomes public in step 1 of the first deploy, before OpenTofu creates the Environment. GitHub Environments on a private repository need a paid plan. On a public repository they work on the free plan.

OpenTofu writes the GitHub Environment `production`:

| Name | Kind |
|---|---|
| `SCW_ACCESS_KEY`, `SCW_SECRET_KEY` | secret (`nosey-ci` key) |
| `SCW_DEFAULT_PROJECT_ID`, `SCW_DEFAULT_REGION`, `SCW_DEFAULT_ORGANIZATION_ID` | variable. The `scw` CLI reads these names |
| `SCW_REGISTRY_ENDPOINT` | variable |
| `SCW_BACKEND_CONTAINER_ID`, `SCW_WEB_CONTAINER_ID` | variable |
| `BACKEND_PUBLIC_URL` | variable |
| `WEBFUSE_API_BASE`, `WEBFUSE_SPACE_ID`, `WEBFUSE_EXTENSION_ID` | variable |
| `WEBFUSE_SPACE_KEY` | secret |

- The Environment allows deployments from `main` only.
- Deploy jobs set `environment: production`. Pull request jobs do not, so they never see a secret.

One workflow per part. A path filter starts it. `packages/contract/**` starts the backend, web and extension workflows.

| Workflow | Paths | On pull request | On push to `main` |
|---|---|---|---|
| `backend.yml` | `backend/**` | tests, lint | build image, push `nosey-backend:<sha>`, deploy |
| `web.yml` | `web/**` | tests, lint | build image, push `nosey-web:<sha>`, deploy |
| `extension.yml` | `extension/**` | tests, lint | build zip, upload to Webfuse |
| `infra.yml` | `infra/**` | `fmt`, `validate` | same |
| `repo.yml` | all | `gitleaks`, Markdown link check | same |

- Deploy: `scw registry login`, `docker buildx build --platform linux/amd64 --push`, then `scw container container update <id> image=<image>`. If the image did not change, the script runs `scw container container redeploy <id>` (flags checked with `scw container container update --help`).
- If `SCW_*_CONTAINER_ID` is empty, the deploy script pushes the image and exits 0. The first CI run then does not fail.
- The deploy scripts live in each part (`backend/scripts/deploy.sh`, `web/scripts/deploy.sh`, `extension/scripts/deploy.sh`). The same script runs locally and in CI. Only the source of the values differs.

## Webfuse setup

Source: the REST API schema at https://webfuse.com/api/schema/ and https://dev.webfu.se/webhooks/. The API host for this Space is `WEBFUSE_API_BASE` (`https://surfly.online`).

`infra/scripts/webfuse-webhook.sh` (`make webhook`):

1. `GET {WEBFUSE_API_BASE}/api/spaces/{space_id}/webhooks/` with `Authorization: Token <WEBFUSE_SPACE_KEY>`.
2. If a webhook with URL `https://nosey-api.mdijkstra.dev/webhooks/webfuse` exists, stop. A second run creates no copy.
3. Else `POST` the same path with:

```json
{
  "name": "nosey",
  "url": "https://nosey-api.mdijkstra.dev/webhooks/webfuse",
  "enabled": true,
  "ssl_verification": true,
  "categories": ["space.session.started", "space.session.ended"]
}
```

## First deploy order

0. **Manual, the owner (Webfuse Studio):**
   - Create the Space as a Solo Space, with a custom domain if the plan allows it (else users get a consent prompt for the content script).
   - In Space settings → API, generate the REST key (`rk_…`) and the webhook secret.
   - The extension is not created by hand. The deploy script creates it on the first run (`EXTENSION.md`, Deploy).
   - Put the values in `infra/.env` and `infra/terraform.tfvars`.
1. **Bootstrap:**
   - Run `gitleaks` on the full history. If it is clean, make the repository public (`gh repo edit --visibility public --accept-visibility-change-consequences`).
   - `scw object bucket create name=nosey-tfstate region=nl-ams` in the main project.
   - Write `state_passphrase` to `infra/.env`.
2. `make init`, `make apply` with empty image tags: project, registry, VPC, private network, database, users, privileges, IAM, GitHub Environment.
3. Build and push the first images locally: `backend/scripts/deploy.sh` and `web/scripts/deploy.sh` (no container yet, so they push only). Tag = short git SHA.
4. Set `backend_image_tag` and `web_image_tag` to that tag. `make apply`: containers, DNS records, domain bindings. The backend runs the migration when it starts.
5. Check: `https://nosey-api.mdijkstra.dev/healthz` and `https://nosey.mdijkstra.dev` answer.
6. `make webhook`.
7. `extension/scripts/deploy.sh`.
8. Open one session in the Space. Then:
   - check that the webhook arrived and the signature matched (backend log)
   - read the logged ingest `Origin`, set `backend_cors_origin`, `make apply`
   - save the captured delivery as a test fixture
