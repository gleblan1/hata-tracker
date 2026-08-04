# Build
FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/hata-tracker ./cmd/bot

# Run
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/hata-tracker /app/hata-tracker
ENV DATABASE_PATH=/data/hata.db
ENV POLL_INTERVAL_SEC=75
ENV MAX_LISTING_AGE_MIN=5
ENV MAX_ALERTS_PER_TICK=5
VOLUME ["/data"]
CMD ["/app/hata-tracker"]
