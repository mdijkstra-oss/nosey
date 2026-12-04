# CI identity: pushes images, updates the two containers and uploads the
# dashboard files. Registry, Containers and Object Storage IAM stop at the
# project, so this key reaches every registry namespace, container and bucket
# in nosey, and nothing outside it. The web bucket policy must also name it
# (web.tf).

resource "scaleway_iam_application" "ci" {
  name            = "nosey-ci"
  description     = "nosey GitHub Actions: pushes images, deploys containers, uploads the dashboard."
  organization_id = var.organization_id
}

resource "scaleway_iam_policy" "ci" {
  name            = "nosey-ci"
  description     = "Registry push, container deploy and dashboard upload in the nosey project only."
  organization_id = var.organization_id
  application_id  = scaleway_iam_application.ci.id

  rule {
    project_ids = [scaleway_account_project.nosey.id]
    permission_set_names = [
      "ContainerRegistryFullAccess",
      "ContainersFullAccess",
      "ObjectStorageReadOnly",
      "ObjectStorageObjectsWrite",
    ]
  }
}

resource "scaleway_iam_api_key" "ci" {
  application_id = scaleway_iam_application.ci.id
  description    = "GitHub Environment production of mdijkstra-oss/nosey."
  expires_at     = var.api_key_expires_at

  # The S3 API takes no project, so the key reaches buckets of this project only.
  default_project_id = scaleway_account_project.nosey.id
}
