# Build context is the repo root (see docker-compose.yml): the shared api/ module holds openapi.yaml.
FROM golang:1.26-alpine AS build
WORKDIR /src/backends/go
COPY api /src/api
COPY backends/go/go.mod backends/go/go.sum ./
RUN go mod download
COPY backends/go .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /allocation ./cmd/allocation

FROM gcr.io/distroless/static-debian12
COPY --from=build /allocation /allocation
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/allocation"]
