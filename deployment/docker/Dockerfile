FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY . .
RUN make generate && CGO_ENABLED=0 go build -o /account .
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /account /account
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/account"]
