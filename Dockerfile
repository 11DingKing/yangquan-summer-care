FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 GOTOOLCHAIN=local go build -trimpath -ldflags="-s -w" -o /out/summer-care-server ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/summer-care-server /app/summer-care-server
RUN mkdir -p /app/data && chown -R 65532:65532 /app
USER 65532:65532
ENV CARE_ADDR=:8080 CARE_DB_PATH=/app/data/summer-care.db
EXPOSE 8080
ENTRYPOINT ["/app/summer-care-server"]
