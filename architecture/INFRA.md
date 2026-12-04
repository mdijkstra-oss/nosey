# Infra architecture

OpenTofu in `/infra`. The layout follows the homepage infra (`mdijkstra-oss/homepage.infra`), so both repositories work the same way. Setup and deploy steps are in [`infra/README.md`](../infra/README.md).

## Scaleway project

nosey has its own Scaleway project, `nosey` (reason in `project.tf`). The state bucket and the DNS zone stay in the main project ("Personal CV").

- An API key reaches Object Storage in its default project only (homepage infra, commit `ebe80d0`). The local `scw` key defaults to the main project, so the state bucket `nosey-tfstate` is there. The `Makefile` then needs no second `scw` profile.

## Containers

- The private endpoint has the format `http://<CONTAINER_ID>.<PRIVATE_NETWORK_ID>.internal`. Resources on a private network of the same VPC can call it. HTTPS on it needs the Scaleway private endpoint CA ([use-private-networks](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/use-private-networks.mdx)). So the gateway uses plain HTTP and removes the `Authorization` header first (`GATEWAY.md`).
- The provider docs do not say if `https_connections_only` applies to the private endpoint. The backend leaves it at `false`, because its public endpoint is off. The gateway sets it to `true`.
- The container `timeout` (default 300 seconds) also cuts SSE streams. Both containers keep the default. The browser reconnects by itself. The gateway's timeout must not be lower than the backend's, because the gateway is in the same request path.
- Backend `min_scale` is 1. The live stream holds no connection between requests (`BACKEND.md`, Live updates (SSE)), so scale to zero could work, but it is not tested.
- Known gap: the base images use tags, not digests (`backend/Dockerfile`, `gateway/Dockerfile`), so a build can get another image under the same tag. Nothing updates the tags, and nothing scans the images.
- Images are built for `linux/amd64`. A Mac builds `arm64` by default, so every build passes `--platform linux/amd64`.

## Web bucket

The built dashboard is in an Object Storage bucket (`web.tf`). Users reach it through the gateway (`GATEWAY.md`, Routes).

- A website set up through the API is not public until a bucket policy allows `s3:GetObject` to everyone ([bucket-website](https://github.com/scaleway/docs-content/blob/main/pages/object-storage/buckets/bucket-website.mdx), Make your website public). So anyone who knows the endpoint can read the files. They hold no secret and no data.
- A bucket policy denies each principal it does not name, also one that IAM allows ([bucket-policy-examples](https://github.com/scaleway/docs-content/blob/main/pages/object-storage/access-control/bucket-policy-examples.mdx), Combine IAM and bucket policies). So the policy also names `nosey-ci` (upload) and the operator user (`tofu plan` reads the bucket settings). The operator must be a user, not an application.
- The policy uses version `2023-04-17`. Version `2012-10-17` is deprecated ([bucket-policies](https://github.com/scaleway/docs-content/blob/main/pages/object-storage/access-control/bucket-policies.mdx)).
- The S3 API takes no project. It uses the default project of the API key ([using-api-key-object-storage](https://github.com/scaleway/docs-content/blob/main/pages/iam/api-cli/using-api-key-object-storage.mdx)). So each bucket resource sets `project_id`, and the `nosey-ci` key has `default_project_id` = `nosey`.
- A new Object Storage IAM permission can take up to 5 minutes to apply (same page).

## Database privileges

Users created after the instance have no permissions, and `GRANT CONNECT` is not allowed on managed databases (Scaleway docs). So each user needs a `scaleway_rdb_privilege` (`database.tf`).

- The table grants come from the migration SQL at every start (`BACKEND.md`, Database schema). It revokes first, so a drift is reset at the next start.

## Database migrations

The backend runs the migration at start as the owner role (`BACKEND.md`, Migration at start).

### Known trade-off: the owner password is in the backend container

Postgres gives the owner of a table every privilege, whatever the grants say.

- What holds: every request path uses the app role. No HTTP request can update or delete an audit row.
- What does not hold: an attacker who controls the container can read `DATABASE_OWNER_URL` and delete audit rows.
- Why we accept it: the schema changes rarely, and one container with a start-up migration is much simpler for this assignment.
- Production fix: run the migration as a separate job that alone holds the owner password, for example a Serverless Job on the private network.

## Local database

`infra/local/compose.yaml` stands in for the Scaleway database and, with the profile `stack`, for the whole deployment (`GATEWAY.md`, Local stack). `initdb/01-roles.sql` must create the same users and database as `database.tf`. The `check-backend` job of `.github/workflows/deploy.yml` runs the same SQL files with `psql`.

## Domains

The zone `mdijkstra.dev` is in Scaleway Domains and DNS, in the main project. OpenTofu does not declare it. nosey adds only its own records.

- Never add a `nosey*` record to the homepage infra. Two states that own one record overwrite each other.

## Values

Secrets come from `infra/.env` (gitignored) as `TF_VAR_*`. `infra/terraform.tfvars` is committed and holds no secret.

## State and apply

- OpenTofu runs locally through the `Makefile`. CI never runs `tofu apply` or `plan`.

## CI/CD

- GitHub Environments on a private repository need a paid plan. So the repository becomes public before OpenTofu creates the Environment (First deploy order, step 1).
- The Environment `production` allows deployments from a tag `v*` only (`github.tf`). The policy does not look at the branch, so a tag on any commit deploys. Only the deploy jobs set `environment: production`, so the check jobs never see a secret.
- Why a tag starts the deploy, and why the workflow runs the checks first: `ARCHITECTURE.md` (Checks and deploy).
- The same deploy scripts run locally and in CI. Only the source of the values differs.
- `scripts/deploy-web.sh` uses the AWS CLI, the client the Scaleway docs use ([cli-tools-and-clients](https://github.com/scaleway/docs-content/blob/main/pages/object-storage/api-clients/cli-tools-and-clients.mdx)).

## Webfuse setup

Source: the REST API schema at https://webfuse.com/api/schema/ and https://dev.webfu.se/webhooks/.

- The webhook subscribes to `space.session.started`, `space.session.ended` and `space.session.client_log_added`. `make webhook` creates it, or sets the categories of the existing one (`infra/scripts/webfuse-webhook.sh`).
- The Audit Log App must be on: without it, `log()` writes no client log and Webfuse sends no `client_log_added` (https://dev.webfu.se/audit-log-app/). `make audit-log` turns it on (`infra/scripts/webfuse-audit-log.sh`). It saves its files in the one storage app of the Space.

## First deploy order

The steps are in [`infra/README.md`](../infra/README.md#first-deploy-order). Step 1 makes the repository public.
