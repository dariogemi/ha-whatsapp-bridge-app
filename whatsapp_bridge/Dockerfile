ARG BUILD_FROM=alpine:3.21

FROM golang:alpine AS builder
WORKDIR /src
RUN apk add --no-cache gcc musl-dev sqlite-dev
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/ .
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /out/wa-gateway .

FROM ${BUILD_FROM}
RUN apk add --no-cache ca-certificates tzdata sqlite-libs ffmpeg
COPY --from=builder /out/wa-gateway /usr/local/bin/wa-gateway
EXPOSE 8765
ENTRYPOINT ["/usr/local/bin/wa-gateway", "--ha-options", "/data/options.json", "--store-dir", "/data/store"]
