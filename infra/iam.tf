# CI identity: pushes images and updates the three containers. Registry and
# Containers IAM stop at the project, so this key reaches every registry
# namespace and container in nosey, and nothing outside it.

resource "scaleway_iam_application" "ci" {
  name            = "nosey-ci"
  description     = "nosey GitHub Actions: pushes images and deploys containers."
  organization_id = var.organization_id
}

resource "scaleway_iam_policy" "ci" {
  name            = "nosey-ci"
  description     = "Registry push and container deploy in the nosey project only."
  organization_id = var.organization_id
  application_id  = scaleway_iam_application.ci.id

  rule {
    project_ids = [scaleway_account_project.nosey.id]
    permission_set_names = [
      "ContainerRegistryFullAccess",
      "ContainersFullAccess",
    ]
  }
}

resource "scaleway_iam_api_key" "ci" {
  application_id     = scaleway_iam_application.ci.id
  description        = "GitHub Environment production of mdijkstra-oss/nosey."
  expires_at         = var.api_key_expires_at
  default_project_id = scaleway_account_project.nosey.id
}
