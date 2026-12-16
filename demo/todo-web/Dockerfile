# ---- Build stage ----
FROM node:24-alpine AS builder

WORKDIR /src

# Install dependencies first so this layer is cached until the lockfile changes.
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
RUN npm run build

# ---- Runtime stage ----
# nginx-unprivileged: listens on 8080 and runs as uid 101, so it works with
# runAsNonRoot and all capabilities dropped.
FROM nginxinc/nginx-unprivileged:1.29-alpine

# Where /api/todos is proxied to. In Kubernetes this is the backend Service.
ENV API_UPSTREAM=backend-todo:8080

COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=builder /src/dist /usr/share/nginx/html

EXPOSE 8080
