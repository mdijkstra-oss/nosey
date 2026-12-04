# infra

OpenTofu for nosey on Scaleway (`nl-ams`). The reasons are in [`architecture/INFRA.md`](../architecture/INFRA.md). OpenTofu does not manage the state bucket, the DNS zone or the Webfuse Space.

## First deploy order

Run the `make` targets in `infra/`, the scripts from the repository root.

0. **Manual, the owner (Webfuse Studio):**
   - Create the Space as a Solo Space, with a custom domain if the plan allows it (else users get a consent prompt for the content script).
   - In Space settings → API, generate the REST key (`rk_…`) and the webhook secret.
   - The extension is not created by hand. The deploy script creates it on the first run (`EXTENSION.md`, Deploy).
   - Put the values in `infra/.env` and `infra/terraform.tfvars`.
1. **Bootstrap:**
   - `make secrets-scan` in the repository root. If it is clean, make the repository public (`gh repo edit --visibility public --accept-visibility-change-consequences`).
   - Log in: `scw init` (main project) and `gh auth login`. The `Makefile` reads its credentials from both.
   - `scw object bucket create name=nosey-tfstate region=nl-ams` in the main project.
   - `cp .env.example .env` and fill it. `TF_VAR_state_passphrase` needs at least 16 characters. Keep a copy in a password manager: a lost passphrase is a lost state.
2. `make init`, `make plan`, `make apply` with empty image tags.
3. Push the first images: `SCW_REGISTRY_ENDPOINT="$(make -s -C infra get KEY=registry_endpoint)" scripts/deploy-container.sh backend`, then the same with `gateway`. No container exists yet, so the script pushes only.
4. Set `backend_image_tag` and `gateway_image_tag` in `terraform.tfvars` to the tag the script printed. `make plan`, `make apply`. Do not resolve `nosey.mdijkstra.dev` or `nosey-api.mdijkstra.dev` before this apply: the zone caches "does not exist" for up to one hour.
5. Upload the dashboard from the repository root: `pnpm --filter web build`, then `AWS_ACCESS_KEY_ID="$(scw config get access-key)@$(make -s -C infra get KEY=project_id)" AWS_SECRET_ACCESS_KEY="$(scw config get secret-key)" WEB_BUCKET="$(make -s -C infra get KEY=web_bucket)" scripts/deploy-web.sh`. The `@<project id>` suffix makes the local key act in the `nosey` project ([using-api-key-object-storage](https://github.com/scaleway/docs-content/blob/main/pages/iam/api-cli/using-api-key-object-storage.mdx), Overriding the preferred Project).
6. Check:
   - `https://nosey-api.mdijkstra.dev/healthz` answers `200` (the gateway). `https://nosey.mdijkstra.dev` and `/v1/sessions` ask for the login and answer with it (web bucket and backend through the gateway). The login password: `make get KEY=basic_auth_password`.
7. `make webhook` and `make audit-log`.
8. `extension/scripts/deploy.sh`. Set `webfuse_extension_id` in `terraform.tfvars` to the id it prints, then `make plan`, `make apply`.
9. Open one session in the Space. Then:
   - check that the webhook arrived and the signature matched (backend log)
   - check that a navigation from the session is in the dashboard (the Audit Log App and `client_log_added` work)
   - save the captured delivery as a test fixture

## Move the existing deployment to the gateway and the web bucket

The deployment today: the domains are on the backend and web containers, both public, and the backend checks the login. The target: the gateway holds both domains and the login, the backend is private, and the web bucket replaces the web container. This order moves the domains with the least downtime. It never makes the backend public without the login.

1. Pick a time with no live session. While Scaleway configures a new custom domain, callers get `404` ([add-a-custom-domain-to-a-container](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/add-a-custom-domain-to-a-container.mdx), Technical details). Webfuse retries a failed webhook, so no event is lost.
2. From the branch, before the merge: push the backend and gateway images with one tag. Leave `SCW_*_CONTAINER_ID` unset, so the script pushes only: `scripts/deploy-container.sh backend <tag>` and `scripts/deploy-container.sh gateway <tag>`.
3. Set `gateway_image_tag = "<tag>"` in `terraform.tfvars`. This change already removed `web_image_tag`. `make plan`. The plan must show:
   - the web bucket, its website configuration and its policy created
   - the deployment policy of the `production` Environment replaced: the branch `main` goes, the tag `v*` comes
   - the `nosey-ci` IAM policy updated, the GitHub variable `WEB_BUCKET` created and `SCW_WEB_CONTAINER_ID` destroyed
   - the gateway container created
   - the backend updated in place: private endpoint on, public endpoint off, environment changed
   - the web container destroyed
   - the records `api` and `dashboard` updated in place (moved from `backend` and `web`)
   - the domain bindings `api` and `dashboard` replaced (moved from `backend` and `web`, destroy first)
   - no change to the database
4. `make apply`. Right after it, from the repository root:
   - put the new image on the backend: `SCW_BACKEND_CONTAINER_ID=$(make -s -C infra get KEY=backend_container_id) scripts/deploy-container.sh backend <tag>`
   - upload the dashboard as in First deploy order, step 5. Until then, the dashboard shows the bucket's error answer.
   - The old backend image needs `BACKEND_BASIC_AUTH_*`. The apply removes it, so the old image does not start. If the apply waits on the backend, run the backend command in a second terminal.
   - If the apply fails because the old image does not start, run the backend command, then `make plan` and `make apply` again. That plan must show only what the failed apply did not finish. It must show no change to the backend or the database.
5. Check as in First deploy order, step 6. A domain binding that is still in `error` after 3 minutes failed its HTTP-01 check ([custom-domain-in-error-status](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/troubleshooting/custom-domain-in-error-status.mdx)).
6. Merge to `main`, then push a tag `v*`. `deploy.yml` runs every check and then deploys the backend, the gateway, the web files and the extension. A tag before the apply of step 4 cannot deploy: the Environment still allows only `main`. The new Object Storage permission of `nosey-ci` can take up to 5 minutes to apply. A `deploy-web` job that fails with `AccessDenied` in that time can run again.

- Why the backend image changes last: the new backend has no login. It must not run while it has a public endpoint or a domain.
- Why one apply moves both domains: a binding is replaced, and the replace destroys the old binding before it creates the new one. The Scaleway docs do not say if one host can be bound to two containers.
- Why the web container goes in the same apply: its domain moves to the gateway, so nothing reaches it after the apply.
- Downtime: a few minutes. It lasts from the start of the apply until the new backend runs, the files are in the bucket and the gateway domains are ready. Scaleway has no way to move an active domain without downtime ([add-a-custom-domain-to-a-container](https://github.com/scaleway/docs-content/blob/main/pages/serverless-containers/network-and-security/add-a-custom-domain-to-a-container.mdx), Migrating an active domain).
