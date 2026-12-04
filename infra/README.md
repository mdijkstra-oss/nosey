# infra

Desired-state OpenTofu for nosey on Scaleway (`nl-ams`). The design and the reasons are in [`architecture/INFRA.md`](../architecture/INFRA.md).

## What it manages

- The Scaleway project `nosey`, its registry namespace, VPC and private network.
- The managed PostgreSQL 17 instance (private network only), the database `nosey`, the users `nosey_owner` and `nosey_app` and their privileges.
- The containers `nosey-prod-gateway` and `nosey-prod-backend`. Both DNS records in `mdijkstra.dev` and both custom domains are on the gateway. The backend has a private endpoint only.
- The bucket `nosey-mdijkstra-web` with website hosting and its bucket policy. It holds the built dashboard.
- The IAM application `nosey-ci` and its API key.
- The GitHub Environment `production` with the CI variables and secrets.

It does not manage the state bucket, the DNS zone or the Webfuse Space.

## Bootstrap

1. Log in: `scw init` (main project, which holds the state bucket) and `gh auth login`.
2. Create the state bucket once: `scw object bucket create name=nosey-tfstate region=nl-ams`.
3. `cp .env.example .env` and fill it. `TF_VAR_state_passphrase` needs at least 16 characters. Keep a copy in a password manager: a lost passphrase is a lost state.
4. `make init`, `make plan`, `make apply`.

The container image tags in `terraform.tfvars` decide if the containers exist. The web bucket exists in any case. Empty means no container. DNS records and domains exist only with the gateway. The full order is in `INFRA.md` (First deploy order).

## Make targets

| Target | Does |
|---|---|
| `make init` | `tofu init` with the S3 backend |
| `make plan` | writes `tofu.tfplan` |
| `make apply` | applies `tofu.tfplan`, then deletes it |
| `make fmt`, `make validate` | format and check the configuration |
| `make output` | all outputs |
| `make get KEY=<name>` | one raw output, for example `basic_auth_password` |
| `make state` | the resources in the state |
| `make webhook` | registers the Webfuse webhook once (`scripts/webfuse-webhook.sh`, `DRY_RUN=1` to look only) |

The S3 credentials and `TF_VAR_operator_access_key` come from the `scw` profile, `GITHUB_TOKEN` from `gh auth token`, and the secrets from `.env`. Nothing is written to disk.
