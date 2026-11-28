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
FROM docker.io/library/nginx:1.31.7-alpine@sha256:892bb2152464f0c5d8972593a5f5afaf8054552580b699d95f8ff4af08c2d33d

RUN rm /etc/nginx/conf.d/default.conf

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /build/dist /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
