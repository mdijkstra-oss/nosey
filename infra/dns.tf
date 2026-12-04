# The zone is in the main project and is not declared here. These records
# are the only nosey records in it. Never add a nosey* record to the homepage
# infra: two states that own one record overwrite each other.
#
# TTL 60, so a changed record reaches resolvers within a minute. Do not look
# up these names before they exist: the zone caches "does not exist" for up
# to one hour (SOA minimum 3600).

resource "scaleway_domain_record" "api" {
  count = local.gateway_enabled ? 1 : 0

  dns_zone = var.dns_zone
  name     = "nosey-api"
  type     = "CNAME"
  data     = local.gateway_endpoint
  ttl      = 60
}

resource "scaleway_domain_record" "dashboard" {
  count = local.gateway_enabled ? 1 : 0

  dns_zone = var.dns_zone
  name     = "nosey"
  type     = "CNAME"
  data     = local.gateway_endpoint
  ttl      = 60
}

# The records pointed to the backend and web containers before the gateway.
# The move changes each record in place, so the name never disappears.
moved {
  from = scaleway_domain_record.backend
  to   = scaleway_domain_record.api
}

moved {
  from = scaleway_domain_record.web
  to   = scaleway_domain_record.dashboard
}
