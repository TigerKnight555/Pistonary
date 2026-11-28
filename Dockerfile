# Stufe 1: Frontend bauen
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stufe 2: Go-Binary bauen (ohne CGO, statisch)
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/pistonary ./cmd/pistonary

# Stufe 3: Laufzeit
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 10001 pistonary \
 && mkdir /data && chown pistonary /data
COPY --from=build /out/pistonary /usr/local/bin/pistonary
USER pistonary
ENV PISTONARY_ADDR=:8080 PISTONARY_DATA_DIR=/data TZ=Europe/Berlin
EXPOSE 8080
VOLUME /data
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["pistonary"]
