# Go 智能问数：从口径到可恢复查询服务

用Go1.25.7、Gin1.10.0、GORM1.25.12构建合成经营问数服务。SQLite方言1.5.7使用显式modernc驱动1.40.1，业务库只读，事件库独立写入。三个指标为净销售额、支付金额与支付订单数。

先修：Go编程与测试、HTTP/JSON、SQL关联与聚合、可信身份、AI基础及阶段3–5。项目另建源码与数据，不连接现有网站、订单或用户库。

## 文件与正文对照

| 文章 | 文件 |
| --- | --- |
| 指标与数据 | domain.go、main.go、storage.go、storage_test.go |
| 七字段计划 | json.go、plan.go、plan_test.go |
| 退款聚合 | query.go、query_test.go、query_exercise_test.go |
| 权限与预算 | auth.go、budgets_test.go |
| 模型与事件 | provider.go、service.go 及对应测试、service_exercise_test.go |
| HTTP | http.go、http_test.go |
| 评测 | evaluation.go、evaluation_test.go、cases.v1.json |
| 恢复 | snapshot.go、snapshot_test.go、exercises_test.go |

教程正文包含每个阶段需要创建的完整文件。出现差异时按文件和测试定位；不要用覆盖自己项目的方式跳过问题。

## 从完整源码直接运行

Windows PowerShell：

```powershell
$env:CGO_ENABLED = '0'
go mod download all
go test -count=1 -timeout=45s ./...
go build -o knowdata.exe .
./knowdata.exe -command init -home ./knowdata-data
./knowdata.exe -command evaluate -home ./knowdata-data -cases cases.v1.json
./knowdata.exe -command serve -home ./knowdata-data
```

macOS/Linux bash/zsh：

```bash
export CGO_ENABLED=0
go mod download all
go test -count=1 -timeout=45s ./...
go build -o knowdata .
./knowdata -command init -home ./knowdata-data
./knowdata -command evaluate -home ./knowdata-data -cases cases.v1.json
./knowdata -command serve -home ./knowdata-data
```

init只用于新目录；重复执行拒绝。服务默认127.0.0.1:8098。第二个终端的中文请求、事件读取、停止/恢复见PLATFORM_COMMANDS.md。设置CGO_ENABLED=0使间接的默认C驱动不需要C编译器；运行使用代码明确选择的现代纯Go驱动。

默认固定语法离线运行，原始17例应17/17；这是合成标签上的基线，不是模型准确率。真实模型需明确-live和MODEL_BASE_URL、MODEL_NAME、MODEL_API_KEY，发送合成问题与指标口径并可能收费。先看第五课和Preview，不发送真实客户问题。

Windows/Linux具体运行范围在PLATFORM_COMMANDS.md；原生macOS尚未验证。课程项目不提供生产SSO、任意SQL沙箱、企业财务记账、在线备份或多节点能力。

## 阅读源码

storage.go定义双库和初始化；plan.go/json.go定义输入契约；query.go编译参数化SQL；auth.go提供固定教学身份；provider.go限制模型传输；service.go先记录再返回；http.go提供Gin接口；evaluation.go保留固定标签与完整分母；snapshot.go处理停写恢复。WORKBOOK.md有八题完整答案入口与评分。

依赖版本、官方机制文档与许可位置见DEPENDENCIES.md。保留go.mod/go.sum；不向公共仓库提交数据文件、模型密钥。
