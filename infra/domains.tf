# A container domain makes Scaleway issue and renew the certificate. Its
# HTTP-01 check needs the CNAME in public DNS first, so each binding waits on
# its own record.

resource "scaleway_container_domain" "api" {
  count = local.gateway_enabled ? 1 : 0

  container_id = scaleway_container.gateway[0].id
  hostname     = local.api_host

  depends_on = [scaleway_domain_record.api]
}

resource "scaleway_container_domain" "dashboard" {
  count = local.gateway_enabled ? 1 : 0

  container_id = scaleway_container.gateway[0].id
  hostname     = local.dashboard_host

  depends_on = [scaleway_domain_record.dashboard]
}

# The bindings were on the backend and web containers before the gateway. A
# new container_id replaces a binding, and a replace destroys the old binding
# first, so the host is never bound to two containers.
moved {
  from = scaleway_container_domain.backend
  to   = scaleway_container_domain.api
}

moved {
  from = scaleway_container_domain.web
  to   = scaleway_container_domain.dashboard
}
