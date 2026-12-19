# AGENTS.md（yuexi）

跨仓库契约以 `Felix2yu/.github` 为准，尤其是 `docs/api-contract.md`、`docs/backup.md`、
`docs/makefile.md`、`docs/build-script.md`。

## 项目概览

月汐（yuexi）是演出 / 观演记录与周期追踪 Web 应用：账户体系、记录 CRUD、周期预测与统计
看板、通知、导入导出与 PWA。Go 1.27 单二进制（chi + modernc SQLite 纯 Go 驱动，HTML
模板 `embed` 内嵌）。

## 目录

- `cmd/yuexi/`：进程入口（`main.go`、`version.go`）与 `backup` 子命令（`backup.go`）
- `internal/db/`：SQLite 访问与迁移
- `internal/handler/`：HTTP 处理器与页面 / API
- `internal/service/`：业务与周期预测逻辑
- `data/`：本地运行数据（不要提交本机数据）
- `PERFORMANCE_REVIEW.md`：性能记录文档

## 命令

```bash
make build   # 构建二进制
make dev     # 开发运行
make test    # 运行测试
make lint    # vet / 静态检查
make fmt     # gofmt
make docker  # 构建镜像
make clean
```

## HTTP 与运维契约

- 存量路径与响应格式冻结；必须保留免鉴权 `GET /healthz`（`/health` 为别名）。
- 5xx 不回传内部错误细节；用户可见校验文案用自然中文。
- `backup` 子命令：只读打开 SQLite，`VACUUM INTO` 写 stdout、日志走 stderr。
- 环境变量统一 `YUEXI_` 前缀（`YUEXI_DB_PATH`、`YUEXI_PORT` 等）。

## 改动后自查

1. `gofmt -l .` 无输出（跳过生成目录）
2. `go vet ./...`
3. `go test ./...`
4. 涉及模板 / PWA 时确认内嵌资源可正常离线加载

## 不要做

- 不要为统一而重命名存量 `/health` 等路径，只保留别名。
- 不要破坏周期预测与历史数据迁移的兼容性。
- 不要把数据库原始错误拼进 5xx 响应体。
