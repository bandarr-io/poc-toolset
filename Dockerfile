# Multi-stage: the final image carries the binary and nothing else.
# The hosting platform builds this, so it targets the platform's architecture --
# do not assume the arm64 of a developer Mac.

# The React app is built first and its output lands inside internal/webui/dist,
# where //go:embed picks it up during the Go build.
FROM node:24-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./web/
RUN cd web && npm ci --silent
COPY web ./web
RUN cd web && npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /src/internal/webui/dist ./internal/webui/dist
# CGO off => a static binary that runs on a distroless/scratch base.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pocd ./cmd/pocd

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/pocd /app/pocd

# Documentation only; the platform injects the real PORT at runtime (rule 3).
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/pocd"]
