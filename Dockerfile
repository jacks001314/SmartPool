ARG REGISTRY=docker.io/

FROM ${REGISTRY}node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM ${REGISTRY}golang:1.27.4-alpine AS build
ARG GOPROXY=https://mirrors.huaweicloud.com/repository/goproxy,https://goproxy.cn,direct
ARG GOSUMDB=sum.golang.org https://sum.golang.google.cn
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOTOOLCHAIN=local
WORKDIR /src
RUN go env -w GOPROXY="${GOPROXY}" GOSUMDB="${GOSUMDB}"
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/console-api ./cmd/console-api \
 && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/model-gateway ./cmd/model-gateway \
 && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/mock-provider ./cmd/mock-provider

FROM ${REGISTRY}alpine:3.22
RUN apk add --no-cache ca-certificates tini wget \
 && addgroup -S syntropy \
 && adduser -S -G syntropy -h /app syntropy
WORKDIR /app
COPY --from=build /out/console-api /app/console-api
COPY --from=build /out/model-gateway /app/model-gateway
COPY --from=build /out/mock-provider /app/mock-provider
RUN chmod 0755 /app/console-api /app/model-gateway /app/mock-provider
COPY --from=web /src/web/dist /app/web
ENV STATIC_DIR=/app/web
USER syntropy
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["/app/console-api"]
