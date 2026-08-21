# Multi-stage: the final image carries the binary and nothing else.
# The hosting platform builds this, so it targets the platform's architecture --
# do not assume the arm64 of a developer Mac.

FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO off => a static binary that runs on a distroless/scratch base.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pocd ./cmd/pocd

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/pocd /app/pocd

# Documentation only; the platform injects the real PORT at runtime (rule 3).
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/pocd"]
