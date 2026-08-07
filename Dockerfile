FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /stream-proxy ./cmd/server

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /stream-proxy /usr/local/bin/stream-proxy
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/stream-proxy"]