# syntax=docker/dockerfile:1
# Build from the repository root, because web is part of the pnpm workspace:
#   docker build --platform linux/amd64 -f web/Dockerfile .

FROM node:26-alpine AS build
WORKDIR /repo
# Node 25 and later ship without corepack.
RUN npm install --global corepack@latest && corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY web/package.json web/
COPY packages/eslint-rules/package.json packages/eslint-rules/
COPY packages/contract/package.json packages/contract/
RUN pnpm install --frozen-lockfile --filter web...
COPY web/ web/
RUN pnpm --filter web build

FROM caddy:2.11-alpine
COPY web/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /repo/web/dist /srv
EXPOSE 8080
