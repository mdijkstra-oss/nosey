# The dashboard is static files in a bucket with website hosting. The gateway
# proxies to the website endpoint after the login (GATEWAY.md, Routes).
#
# The S3 API picks the project from the API key, so every bucket resource sets
# project_id. Without it the provider uses the key's default project, and the
# local key defaults to the main project (provider docs,
# docs/resources/object_bucket_policy.md).

resource "scaleway_object_bucket" "web" {
  name       = "nosey-mdijkstra-web"
  project_id = scaleway_account_project.nosey.id
}

# The gateway rewrites every page path to /index.html, so the bucket never gets
# a path that is not a file and needs no error document.
resource "scaleway_object_bucket_website_configuration" "web" {
  bucket     = scaleway_object_bucket.web.name
  project_id = scaleway_account_project.nosey.id

  index_document {
    suffix = "index.html"
  }
}

# A bucket policy denies every principal it does not name, also the operator
# who runs tofu (Scaleway docs, object-storage/access-control/bucket-policy-examples).
data "scaleway_iam_api_key" "operator" {
  access_key = var.operator_access_key
}

resource "scaleway_object_bucket_policy" "web" {
  bucket     = scaleway_object_bucket.web.name
  project_id = scaleway_account_project.nosey.id

  policy = jsonencode({
    Version = "2023-04-17"
    Statement = [
      {
        Sid       = "Website"
        Effect    = "Allow"
        Principal = "*"
        Action    = ["s3:GetObject"]
        Resource  = ["${scaleway_object_bucket.web.name}/*"]
      },
      {
        Sid       = "CiUpload"
        Effect    = "Allow"
        Principal = { SCW = "application_id:${scaleway_iam_application.ci.id}" }
        Action    = ["s3:ListBucket", "s3:PutObject"]
        Resource  = [scaleway_object_bucket.web.name, "${scaleway_object_bucket.web.name}/*"]
      },
      {
        Sid       = "Operator"
        Effect    = "Allow"
        Principal = { SCW = "user_id:${data.scaleway_iam_api_key.operator.user_id}" }
        Action    = ["s3:*"]
        Resource  = [scaleway_object_bucket.web.name, "${scaleway_object_bucket.web.name}/*"]
      },
    ]
  })

  lifecycle {
    precondition {
      condition     = data.scaleway_iam_api_key.operator.user_id != ""
      error_message = "operator_access_key must belong to a user, not an application. The Makefile sets it from the local scw profile."
    }
  }
}
