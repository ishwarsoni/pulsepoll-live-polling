# Multi-stage build: compile with the Go toolchain, ship only the binary.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /pulsepoll .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 appuser
COPY --from=build /pulsepoll /usr/local/bin/pulsepoll
USER appuser
EXPOSE 8080
# PORT, MONGODB_URI, REDIS_URL, JWT_SECRET and FRONTEND_ORIGIN are
# provided by the hosting platform's environment settings.
CMD ["pulsepoll"]
