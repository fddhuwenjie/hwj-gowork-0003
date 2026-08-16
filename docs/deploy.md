# 部署说明

## 环境要求

- Go 1.21+（推荐 go1.26.5，设置 GOTOOLCHAIN=local）
- Docker（支持多架构构建，推荐使用 buildx）

## 本地运行

```bash
go run ./cmd/observatory-service
```

默认监听 `:8080`，可通过环境变量 `PORT` 修改端口。

## 测试与检查

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## 容器构建

仓库根目录提供了两个构建脚本：

- `build_docker.sh`: 构建标准 Docker 镜像（默认 linux/amd64）
- `build_benzhi_docker.sh`: 构建 BENZHI 定制镜像（默认 linux/arm64）

脚本内部已指定平台参数，也可手动执行：

```bash
# amd64
docker build --platform linux/amd64 -t observatory-filter-service:amd64 .

# arm64
docker build --platform linux/arm64 -t observatory-filter-service:arm64 -f benzhi.Dockerfile .
```

## 离线运行

构建完成的镜像不依赖外部网络，可直接在离线环境运行：

```bash
docker run -p 8080:8080 observatory-filter-service:amd64
```

服务启动后即可通过 HTTP 接口访问。

## 验收标准

- 在 go1.26.5、GOTOOLCHAIN=local 环境下，`go test ./...`、`go test -race ./...`、`go vet ./...`、`go build ./...` 全部通过。
- linux/amd64 与 linux/arm64 容器均可构建并运行。
- 容器在无网络环境下可正常启动并提供服务。
