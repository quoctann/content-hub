FROM golang:1.27.5-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /out/app ./cmd/app

FROM alpine:3.25
WORKDIR /app

# Base images lag behind Alpine's security fixes.
RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S app -G app

COPY --from=builder /out/app /app/app
COPY migrations /app/migrations

ENV APP_ENV=prod

USER app

EXPOSE 8080

CMD ["./app"]
