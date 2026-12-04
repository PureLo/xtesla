ARG GO_IMAGE=golang:alpine

FROM ${GO_IMAGE} AS frontend
RUN apk add --no-cache nodejs npm
WORKDIR /src/frontend
ARG NPM_REGISTRY=https://registry.npmjs.org
ARG VITE_MAP_TILE_URL=""
ARG VITE_AMAP_KEY=""
ARG VITE_AMAP_SECURITY_CODE=""
ENV VITE_MAP_TILE_URL=$VITE_MAP_TILE_URL \
    VITE_AMAP_KEY=$VITE_AMAP_KEY \
    VITE_AMAP_SECURITY_CODE=$VITE_AMAP_SECURITY_CODE
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --registry=$NPM_REGISTRY
COPY frontend/ ./
RUN npm run build

FROM ${GO_IMAGE} AS backend
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /src/backend
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY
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
