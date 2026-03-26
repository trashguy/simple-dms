FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 \
    go build -ldflags="-s -w -X main.version=dev" \
    -o /bin/simple-dms ./cmd/server

FROM golang:1.25-alpine AS migrate-builder

RUN go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /bin/simple-dms /usr/local/bin/simple-dms
COPY --from=migrate-builder /go/bin/migrate /usr/local/bin/migrate
COPY migrations/ /migrations/

USER nonroot:nonroot

EXPOSE 8080 9090

ENTRYPOINT ["simple-dms"]
