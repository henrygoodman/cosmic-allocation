FROM rust:1.88-slim-bookworm AS build
WORKDIR /src
COPY Cargo.toml Cargo.lock ./
COPY src ./src
RUN cargo build --release --locked

FROM debian:bookworm-slim
COPY --from=build /src/target/release/allocation /usr/local/bin/allocation
ENV PORT=8080
EXPOSE 8080
CMD ["allocation"]
