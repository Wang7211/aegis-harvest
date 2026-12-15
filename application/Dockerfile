
# 第一阶段：构建阶段
FROM golang:1.27.4 AS backendbuilder
ENV GOPROXY=https://goproxy.cn,direct
# 设置工作目录
WORKDIR /app
COPY --from=mpbft / /blockchain/mpbft
# 复制 go.mod 和 go.sum 文件
COPY backend/go.mod backend/go.sum ./
# 下载依赖
RUN go mod download
# 复制后端代码
COPY backend/ ./
# 编译 Go 程序为静态二进制文件
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o server .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o authority ./cmd/authority
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o edgeproxy ./cmd/edgeproxy
RUN CGO_ENABLED=0 GOOS=js GOARCH=wasm go build -o crypto.wasm ./cmd/cryptowasm
RUN cp /usr/local/go/lib/wasm/wasm_exec.js /app/wasm_exec.js

# 使用轻量级 Node.js 镜像作为前端构建环境
FROM node:24.22.3-alpine AS webbuilder
# 设置工作目录
WORKDIR /app/web
# 配置 npm 镜像源为国内镜像
RUN npm config set registry https://registry.npmmirror.com
# 复制前端代码到镜像中
COPY ./web .
COPY --from=backendbuilder /app/crypto.wasm /app/wasm_exec.js ./public/crypto/
# 安装前端依赖并构建
RUN npm ci && npm run build:prod
# 使用轻量级 Alpine Linux 镜像作为运行环境
FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata

# 设置工作目录
WORKDIR /app
# 复制前端构建的产物到运行环境
COPY --from=backendbuilder /app/settings/config_docker.yaml ./settings/config.yaml
COPY --from=backendbuilder /app/server ./server
COPY --from=backendbuilder /app/authority ./authority
COPY --from=backendbuilder /app/edgeproxy ./edgeproxy
LABEL org.fabrictrace.version="2.0"
COPY --from=webbuilder /app/web/dist ./dist
# 设置可执行权限（如果需要）
RUN chmod +x ./server
RUN mkdir -p files/images files/uploadfiles files/downloadfiles
# 暴露后端服务端口
EXPOSE 9090
# 启动后端服务
CMD ["./server"]
