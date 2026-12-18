# =============================================================================
# Stage 1: Build
# =============================================================================
FROM node:22-alpine AS builder

# The registry download fails intermittently on CI runners (deploys on
# 2026-11-28 failed here twice), so retry it with backoff.
RUN corepack enable && for attempt in 1 2 3 4 5; do \
      corepack prepare pnpm@10.33.0 --activate && exit 0; \
      echo "corepack prepare failed (attempt $attempt); retrying" >&2; sleep $((attempt * 5)); \
    done; exit 1

WORKDIR /build

COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY . .
RUN pnpm build

# =============================================================================
# Stage 2: Serve with Nginx
# =============================================================================
FROM docker.io/library/nginx:1.31.11-alpine@sha256:25a0ee122bb000ec1286aa01f6dd34c8e01fb1a2c730e723398c513093cdc2c8

RUN rm /etc/nginx/conf.d/default.conf

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /build/dist /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
