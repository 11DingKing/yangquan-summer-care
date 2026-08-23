# BENZHI_README

## 项目说明

- 项目：11DingKing/yangquan-summer-care
- 项目用途：阳泉暑期托管协同服务面向双职工家庭的暑期照护需求，为矿区 37 个暑托班统一编排课业辅导、非遗体验、体能锻炼、安全研学和户外活动。返乡大学生、退役军人、消防救援人员等导师以统一的身份、场地、课程资源和安全事件流程协作，后台任务负责物资与活动执行，审计记录保证每次关键操作可追溯。
- Go 工具链：`golang:1.24`
- 前端工具链：无

## 标准构建、运行和测试命令

进入容器后执行：

```bash
# 编译
cd '/app' && GOTOOLCHAIN=local go build ./...

# 启动
cd '/app' && GOTOOLCHAIN=local go run ./cmd/server

# 测试
cd '/app' && GOTOOLCHAIN=local go test ./...
```

## Docker 构建和进入容器

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh benzhi-task-68-amd64 linux/amd64
./build_benzhi_docker.sh benzhi-task-68-arm64 linux/arm64
docker run -it benzhi-task-68-amd64:latest
docker run -it --platform linux/arm64 benzhi-task-68-arm64:latest
```

## 题目验证命令

1. 预期退出码 0：`go test ./internal/service -run '^TestUserDeactivationLeavesAuditTrail$' -count=1`
2. 预期退出码 0：`go test ./...`
3. 预期退出码 0：`GOTOOLCHAIN=local go build -buildvcs=false ./... && GOTOOLCHAIN=local go vet ./...`
