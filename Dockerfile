# 传令 Crier 服务版镜像：无界面守护进程 + 浏览器界面。
# 只支持网口打印机（ESC/POS over TCP 9100），USB 打印依赖 Windows 假脱机。
#
# 基础镜像与 Go 模块代理都做成了构建参数，网络受限时可以换成镜像站：
#   docker build \
#     --build-arg GO_IMAGE=docker.m.daocloud.io/library/golang:1.23-bookworm \
#     --build-arg RUNTIME_IMAGE=docker.m.daocloud.io/library/alpine:3.20 \
#     --build-arg FONT_IMAGE=docker.m.daocloud.io/library/debian:bookworm-slim \
#     --build-arg GOPROXY=https://goproxy.cn,direct \
#     --build-arg GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org" .

ARG GO_IMAGE=golang:1.23-bookworm
ARG FONT_IMAGE=debian:bookworm-slim
ARG RUNTIME_IMAGE=alpine:3.20

FROM ${GO_IMAGE} AS build
ARG VERSION=dev
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
ENV GOPROXY=${GOPROXY} \
    GOSUMDB=${GOSUMDB}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN set -eux; \
    ldflags="-s -w -X github.com/Zhuym07/crier/internal/version.Value=${VERSION}"; \
    for cmd in crierd crier-email crier-telegram; do \
      CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "$ldflags" -o "/out/${cmd}" "./cmd/${cmd}"; \
    done

# 小票页眉是位图渲染，必须有中文字体。这里只取两个 ttc 文件，整个字体包的
# 体积留在被丢弃的中间层里。
FROM ${FONT_IMAGE} AS fonts
RUN apt-get update \
 && apt-get install -y --no-install-recommends fonts-noto-cjk \
 && mkdir -p /fonts \
 && cp /usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc /fonts/ \
 && cp /usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc /fonts/

FROM ${RUNTIME_IMAGE}
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -g 10001 crier \
 && adduser -u 10001 -G crier -h /app -D -s /sbin/nologin crier \
 && mkdir -p /usr/share/fonts/opentype/noto /data \
 && chown crier:crier /data
COPY --from=fonts /fonts/ /usr/share/fonts/opentype/noto/

WORKDIR /app
COPY --from=build --chown=crier:crier /out/ /app/
COPY --chown=crier:crier frontend/ /app/web/

ENV XDG_CONFIG_HOME=/data \
    TZ=Asia/Shanghai
VOLUME ["/data"]
EXPOSE 8787
USER crier

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s \
  CMD wget -qO- http://127.0.0.1:8787/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/crierd"]
CMD ["-addr", "0.0.0.0:8787", "-web", "/app/web"]
