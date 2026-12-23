FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service ./ads/internal/cmd/ads-api

# The runtime image holds only the binary, and runs as an unprivileged user.
FROM alpine:3.21

RUN adduser -D -H -u 10001 app
COPY --from=build /service /service
USER app

ENTRYPOINT ["/service"]
