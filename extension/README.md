# Extension

The Webfuse extension. Why it works as it does: [`architecture/EXTENSION.md`](../architecture/EXTENSION.md).

## Set up

1. Install the workspace from the repository root: `pnpm install`.
2. `cp extension/.env.example extension/.env`. Fill in `WEBFUSE_SPACE_ID` and `WEBFUSE_SPACE_KEY` (the REST key from Space settings → API in Webfuse Studio).

## Build and test

From the repository root:

- `pnpm --filter @nosey/extension build`: writes `extension/build/` and `extension/nosey-extension.zip`.
- `pnpm --filter @nosey/extension test`, `… lint`, `… typecheck`.

## Deploy

A push to `main` that changes the extension deploys it with GitHub Actions (`.github/workflows/extension.yml`). To deploy by hand:

1. `pnpm --filter @nosey/extension deploy`. `DRY_RUN=1` prints the requests and sends nothing.
2. After the first deploy, put the printed `WEBFUSE_EXTENSION_ID` in `extension/.env`, and set `webfuse_extension_id` in `infra/terraform.tfvars`, then `cd infra && make apply` so CI gets it.
3. Start a new session in the Space. Running sessions keep the old version ([`architecture/EXTENSION.md`](../architecture/EXTENSION.md#deploy), Deploy).
