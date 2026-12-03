# Region and zone are set here, because the local scw profile defaults to
# fr-par and nothing may depend on that default.
provider "scaleway" {
  region = local.region
  zone   = local.zone
}

# Reads GITHUB_TOKEN, which the Makefile exports from `gh auth token`.
provider "github" {
  owner = local.github_owner
}
