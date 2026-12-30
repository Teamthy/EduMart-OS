# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    for cmd in api worker migrate seed; do \
      go build -ldflags="-s -w" -o /out/$cmd ./cmd/$cmd || exit 1; \
    done

# Distroless static: no shell, no package manager, CA certificates and tzdata included.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
# A host that forgets to set EDUMART_ENV gets the strict settings, not the relaxed ones.
ENV EDUMART_VERSION=${VERSION} EDUMART_ENV=production
USER nonroot:nonroot
EXPOSE 8080
# A command and not an entrypoint, so a host can run the worker or migrate from the same image.
CMD ["/usr/local/bin/api"]
