FROM ghcr.io/pnpm/pnpm:12.30.1 AS web
WORKDIR /app
COPY pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm fetch
COPY package.json ./
COPY desktop/package.json desktop/
COPY ui ui
COPY web web
RUN pnpm install --offline --frozen-lockfile
RUN pnpm --filter @zehin/web build

FROM golang:1.27 AS server
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY connectors connectors
COPY server server
COPY web/embed.go web/
COPY --from=web /app/web/dist web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /zehin ./server

FROM debian:13-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 1000 --create-home zehin
COPY --from=server /zehin /usr/local/bin/zehin
EXPOSE 8080
ENTRYPOINT ["zehin"]
