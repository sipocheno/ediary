FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ediary-relay ./cmd/ediary-relay

FROM alpine:3.21
RUN adduser -D -H ediary
USER ediary
COPY --from=builder /out/ediary-relay /usr/local/bin/ediary-relay
VOLUME ["/data"]
ENV EDIARY_RELAY_ADDR=":8790" EDIARY_RELAY_DATA="/data"
EXPOSE 8790
ENTRYPOINT ["/usr/local/bin/ediary-relay"]
