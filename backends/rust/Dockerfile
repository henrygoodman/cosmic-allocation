# Build context is the repo root (see docker-compose.yml), so the shared api/openapi.yaml is visible.
FROM rust:1.88-slim-bookworm AS build
WORKDIR /src/backends/rust
COPY api/openapi.yaml /src/api/openapi.yaml
COPY backends/rust/Cargo.toml backends/rust/Cargo.lock ./
COPY backends/rust/src ./src
RUN cargo build --release --locked

FROM debian:bookworm-slim
COPY --from=build /src/backends/rust/target/release/allocation /usr/local/bin/allocation
ENV PORT=8080
EXPOSE 8080
CMD ["allocation"]
