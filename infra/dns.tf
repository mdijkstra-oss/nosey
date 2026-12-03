# The zone is in the main project and is not declared here. These records
# are the only nosey records in it. Never add a nosey* record to the homepage
# infra: two states that own one record overwrite each other.
#
# TTL 60, so a changed record reaches resolvers within a minute. Do not look
# up these names before they exist: the zone caches "does not exist" for up
# to one hour (SOA minimum 3600).

resource "scaleway_domain_record" "backend" {
  count = local.backend_enabled ? 1 : 0

  dns_zone = var.dns_zone
  name     = "nosey-api"
  type     = "CNAME"
  data     = local.backend_endpoint
  ttl      = 60
}

resource "scaleway_domain_record" "web" {
  count = local.web_enabled ? 1 : 0

  dns_zone = var.dns_zone
  name     = "nosey"
  type     = "CNAME"
  data     = local.web_endpoint
  ttl      = 60
}
