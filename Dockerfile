# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.25.5
ARG ALPINE_VERSION=3.22

FROM golang:${GO_VERSION}-alpine${ALPINE_VERSION} AS build

WORKDIR /src

RUN apk add --no-cache ca-certificates git

# Leverage Docker layer caching for deps
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=0.0.0
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

# Provided automatically by BuildKit when using `docker buildx build`
ARG TARGETOS=linux
ARG TARGETARCH=amd64

# Build a small, reproducible, static Linux binary
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
  go build -trimpath \
  -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
  -o /out/api ./cmd/api

# Build migrate CLI (used at container startup)
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
  go build -trimpath -ldflags="-s -w" \
  -o /out/migrate ./cmd/migrate

FROM alpine:${ALPINE_VERSION} AS runtime

WORKDIR /app

RUN apk add --no-cache ca-certificates && update-ca-certificates

COPY --from=build /out/api /app/api
COPY --from=build /out/migrate /app/migrate
COPY db/migrations /app/db/migrations
COPY entrypoint.sh /app/entrypoint.sh

RUN addgroup -S app && adduser -S app -G app \
  && chmod +x /app/entrypoint.sh \
  && chown -R app:app /app

EXPOSE 8080

USER app:app

ENTRYPOINT ["/app/entrypoint.sh"]
