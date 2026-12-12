FROM docker.io/library/node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN npm install -g "$(node -p 'require("./package.json").packageManager')"
RUN pnpm install --frozen-lockfile
COPY web/index.html web/tsconfig.json web/vite.config.ts ./
COPY web/public ./public
COPY web/src ./src
RUN pnpm run build

FROM docker.io/library/golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
ARG GOPROXY
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/laundry ./cmd/laundry

FROM docker.io/library/alpine:3.23
WORKDIR /app
RUN addgroup -S -g 10001 laundry && adduser -S -D -H -u 10001 -G laundry laundry \
    && mkdir data && chown laundry:laundry data
COPY --from=server /out/laundry /usr/local/bin/laundry
COPY --from=web /src/web/dist ./web/dist
COPY configs ./configs
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/laundry", "-addr", ":8080"]
