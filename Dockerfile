FROM golang:alpine AS frontend
RUN apk add --no-cache nodejs npm
WORKDIR /src/frontend
ARG VITE_MAP_TILE_URL=""
ENV VITE_MAP_TILE_URL=$VITE_MAP_TILE_URL
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:alpine AS backend
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/xtesla ./cmd/server

FROM scratch AS runtime
WORKDIR /app
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=backend /usr/share/zoneinfo/Asia/Shanghai /usr/share/zoneinfo/Asia/Shanghai
COPY --from=backend /out/xtesla /app/xtesla
COPY --from=frontend /src/frontend/dist /app/public

ENV LISTEN_ADDR=:8080 \
    WEB_DIST=/app/public \
    TZ=Asia/Shanghai

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/xtesla"]
