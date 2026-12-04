# syntax=docker/dockerfile:1
FROM caddy:2.11-alpine
# The image gives the binary cap_net_bind_service. Port 8080 does not need it, and a runtime that
# drops the capability would refuse to start a binary that asks for it.
RUN setcap -r /usr/bin/caddy \
	&& addgroup -S caddy && adduser -S -G caddy -H -s /sbin/nologin caddy \
	&& chown -R caddy:caddy /config /data
COPY Caddyfile /etc/caddy/Caddyfile
USER caddy
EXPOSE 8080
