# ---- Build stage ----
FROM golang:1.26-alpine AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY static ./static
RUN CGO_ENABLED=0 go build -o /out/termgo .

# ---- Runtime stage ----
FROM alpine:3.21
WORKDIR /app

RUN mkdir -p /app/data
COPY --from=build /out/termgo /app/termgo

ENV DATA_DIR=/app/data \
    DOMAIN_NAME=localhost \
    HTTP_PORT=8080 \
    TCP_PORT=9999

EXPOSE 8080 9999
VOLUME ["/app/data"]

ENTRYPOINT ["/app/termgo"]
