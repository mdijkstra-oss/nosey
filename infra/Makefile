# Wraps tofu with the S3 backend credentials from the local scw profile, so no
# key is written to disk. Usage: make plan, make apply, make get KEY=<output>.
export AWS_ACCESS_KEY_ID     := $(shell scw config get access-key 2>/dev/null)
export AWS_SECRET_ACCESS_KEY := $(shell scw config get secret-key 2>/dev/null)

# The web bucket policy names the user of this key (web.tf).
export TF_VAR_operator_access_key := $(AWS_ACCESS_KEY_ID)

# The integrations/github provider reads GITHUB_TOKEN.
export GITHUB_TOKEN := $(shell gh auth token 2>/dev/null)

# .env (gitignored) holds TF_VAR_state_passphrase, the Webfuse secrets and the
# WEBFUSE_* values that make webhook reads. Exported, so every target sees them.
-include .env
export

.PHONY: init plan apply fmt validate output get state webhook audit-log

init:
	tofu init

# -input=false: a missing variable is an error, never a prompt.
# apply reads the saved plan, so what is applied is what was reviewed.
plan:
	tofu plan -input=false -out=tofu.tfplan

apply:
	tofu apply -input=false tofu.tfplan
	@rm -f tofu.tfplan

fmt:
	tofu fmt -recursive

validate:
	tofu validate

output:
	tofu output

# One raw value: make get KEY=basic_auth_password
get:
	@tofu output -raw $(KEY)

state:
	@tofu state list

# The webhook URL comes from the state, so it matches the deployed domain.
webhook:
	BACKEND_PUBLIC_URL="$$(tofu output -raw backend_public_url)" scripts/webfuse-webhook.sh

audit-log:
	scripts/webfuse-audit-log.sh
