# A project of its own, because Scaleway IAM scopes Container Registry and
# Serverless Containers to a project. The nosey CI key can then not reach the
# homepage images or containers.
resource "scaleway_account_project" "nosey" {
  name            = "nosey"
  description     = "nosey: Webfuse session activity analyzer."
  organization_id = var.organization_id
}
