# Windows 与 macOS/Linux 操作

Windows 使用 PowerShell 5.1/7，Go 1.25.7；Linux 使用 bash/sh。正文按八个阶段构建，HTTP 中文查询、评测、事件与停写恢复分别由实际运行检查。最近复做环境为 Windows/amd64 Go 1.25.7 与 Linux/amd64 Alpine Go 1.25.14。macOS 提供 bash/zsh 命令，不要求原生验收。

## 从完整源码构建

Windows PowerShell：

```powershell
$env:CGO_ENABLED = '0'
go mod download all
go test -count=1 -timeout=45s ./...
go vet ./...
go mod verify
go build -o knowdata.exe .
$data = Join-Path $PWD 'knowdata-data'
./knowdata.exe -command init -home $data
./knowdata.exe -command serve -home $data
```

macOS/Linux：

```bash
export CGO_ENABLED=0
go mod download all
go test -count=1 -timeout=45s ./...
go vet ./...
go mod verify
go build -o knowdata .
data="$PWD/knowdata-data"
./knowdata -command init -home "$data"
./knowdata -command serve -home "$data"
```

init要求新目录，以后启动省略该命令。如果模块网络不可达，先查看错误是DNS、TLS还是代理连接；必要时按自己的网络选择可信GOPROXY，保留go.sum校验，不关闭校验来绕过下载问题。

## 第二个终端发问题和读取事件

PowerShell：

```powershell
$headers = @{ Authorization = 'Bearer training-east-token' }
$body = @{ question = '2026-11-01到2026-11-04净销售额' } | ConvertTo-Json -Compress
$result = Invoke-RestMethod -Uri 'http://127.0.0.1:8098/query' -Method Post -Headers $headers -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($body))
$result | ConvertTo-Json -Depth 8
Invoke-RestMethod -Uri ('http://127.0.0.1:8098/queries/' + $result.request_id) -Headers $headers
```

bash/zsh：

```bash
curl --fail-with-body http://127.0.0.1:8098/query \
  -H 'Authorization: Bearer training-east-token' \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data '{"question":"2026-11-01到2026-11-04净销售额"}'
request_id='替换为响应中的request_id'
curl --fail-with-body "http://127.0.0.1:8098/queries/$request_id" \
  -H 'Authorization: Bearer training-east-token'
```

预期value=28500、dimension=总计。服务终端Ctrl+C，确认进程退出，原命令使用同一home重启；第二终端用原request_id读旧事件。请求新问题得到新编号不能替代此检查。

## 停止后评测与快照

PowerShell：

```powershell
./knowdata.exe -command evaluate -home $data -cases cases.v1.json
$backup = Join-Path $PWD 'knowdata-backup'
$restored = Join-Path $PWD 'knowdata-restored'
./knowdata.exe -command snapshot -home $data -backup $backup
./knowdata.exe -command restore -home $restored -backup $backup
./knowdata.exe -command evaluate -home $restored -cases cases.v1.json
./knowdata.exe -command serve -home $restored
```

bash/zsh：

```bash
./knowdata -command evaluate -home "$data" -cases cases.v1.json
backup="$PWD/knowdata-backup"
restored="$PWD/knowdata-restored"
./knowdata -command snapshot -home "$data" -backup "$backup"
./knowdata -command restore -home "$restored" -backup "$backup"
./knowdata -command evaluate -home "$restored" -cases cases.v1.json
./knowdata -command serve -home "$restored"
```

在第二终端再读原事件、再发新查询，最后停止恢复后的服务。备份和恢复目标都不得已存在；重复恢复退出2。摘要损坏同样退出2且不建目标。评测不全通过退出1；成功命令退出0。

## 清理自己的练习文件

确认所有进程停止，先看绝对路径。只清理本课程新建的固定目录，不对环境变量或陌生路径使用递归删除。

PowerShell在knowdata-work中：

```powershell
Get-Item -LiteralPath './knowdata-data','./knowdata-backup','./knowdata-restored'
```

bash/zsh在knowdata-work中：

```bash
pwd
ls -ld ./knowdata-data ./knowdata-backup ./knowdata-restored
```

核对无误后可用文件管理器删除这三个练习目录。想重复学习也可以保留旧目录，给新数据与快照指定另一个新名称；普通启动和安装器不会替你清除数据。
