# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0003`
- 项目名称：天文台滤光片借用校准服务
- 项目说明：天文台滤光片借用校准服务，采用标准库 HTTP JSON 接口、内存存储和可注入时钟的中等偏下 Go 项目

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0003:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0003:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0003:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 天文台滤光片借用校准服务

本服务提供天文台滤光片的管理功能，包括滤光片登记、校准结果记录、观测任务预约、领用与归还，以及按波段查询当前可用滤光片。服务使用标准库 HTTP JSON 接口和纯内存存储，无外部依赖，时钟可注入，便于测试。

## 功能特性

- 滤光片登记：录入滤光片基本信息，包括名称、波段、描述。
- 校准结果记录：为滤光片记录校准结果，支持合格（pass）和不合格（fail），并设置有效期。
- 观测任务预约：按时间段预约滤光片，同一滤光片预约时间不得重叠。
- 领用与归还：当前处于预约时段时仅预约人可领用，没有当前预约占用时可直接领用，归还时间不得早于领用时间。
- 可用滤光片查询：按波段查询当前校准有效且未被占用的滤光片。
- 业务规则：校准不合格或已超过有效期的滤光片不能被领用；校准有效期必须晚于校准时间；取消预约后立即释放占用；预约冲突检查。
- 时钟可注入：所有时间判断均使用可注入的时钟接口，方便测试。

## 技术栈

- Go 1.21（go.mod language version）
- 标准库 `net/http`
- 内存存储（带互斥锁）

## 目录结构

```
.
├── cmd/
│   └── observatory-service/
│       └── main.go           # 服务入口
├── internal/
│   ├── clock/
│   │   └── clock.go          # 时钟接口与实现
│   ├── domain/
│   │   └── filter.go         # 领域模型
│   ├── storage/
│   │   └── memory.go         # 内存存储实现
│   ├── service/
│   │   ├── service.go        # 业务逻辑
│   │   └── service_test.go   # 业务逻辑测试
│   └── httpapi/
│       ├── handler.go        # HTTP 处理器
│       └── handler_test.go   # HTTP 接口测试
├── docs/
│   ├── API.md                # API 文档
│   ├── deploy.md             # 部署说明
│   └── example.md            # 使用示例
├── go.mod
└── README.md
```

## 快速开始

### 构建与运行

```bash
go build ./...
go run ./cmd/observatory-service
```

服务默认监听 `:8080`。

### 运行测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## 容器部署

本项目提供完整的 Docker 构建脚本，支持 linux/amd64 和 linux/arm64 架构，镜像构建后可在无网络环境下离线运行。相关文件见仓库根目录的 `Dockerfile`、`benzhi.Dockerfile`、`.dockerignore`、`build_docker.sh`、`build_benzhi_docker.sh` 和 `BENZHI_README.md`。

详细部署说明请参阅 `docs/deploy.md`。

## 使用示例

请参阅 `docs/example.md` 获取完整的 curl 操作示例。

## API 概览

| 方法   | 路径                          | 说明                         |
|--------|-------------------------------|------------------------------|
| POST   | /filters                      | 登记滤光片                   |
| POST   | /filters/{id}/calibrations    | 记录校准结果                 |
| GET    | /filters/available            | 按波段查询可用滤光片         |
| POST   | /reservations                 | 创建预约                     |
| DELETE | /reservations/{id}            | 取消预约                     |
| POST   | /borrows                      | 领用滤光片                   |
| POST   | /returns/{id}                 | 归还滤光片                   |

详细 API 文档见 `docs/API.md`。
