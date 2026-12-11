# 运行版本与机制资料

Go1.25.7，Gin1.10.0，GORM1.25.12，gorm.io/driver/sqlite1.5.7，modernc.org/sqlite1.40.1，gofrs/flock0.8.1，google/uuid1.6.0。完整依赖与校验值在go.mod、go.sum，模块文件不要随逐课学习改写。

SQLite方言显式指定DriverName="sqlite"，使用modernc注册的纯Go驱动。不是方言默认的sqlite3驱动。设置CGO_ENABLED=0构建，不要求C编译器。SQLite引擎版本可用`SELECT sqlite_version()`查看，不能把Go驱动模块版本当作SQLite引擎版本。

```text
go version
go list -m all
go mod verify
go vet ./...
go test -count=1 -timeout=45s ./...
```

首次下载需要网络。GOPROXY与校验服务属于开发环境配置；不要把MODEL_API_KEY写进go.mod、命令日志或源码。模型默认离线；显式-live配置HTTPS前缀、模型名和环境中的密钥才发送问题与口径。客户端不使用环境代理，不跟随重定向；需要企业代理时应先明确配置与数据流，再另外实现和验证。

## 官方机制资料

- Go database/sql context：[取消数据库操作](https://go.dev/doc/database/cancel-operations)、[连接管理](https://go.dev/doc/database/manage-connections)。期限能否中断工作仍要核对驱动与实际查询。
- Go encoding/json：[包文档](https://pkg.go.dev/encoding/json)。宽容解码、重复键、大小写与Unicode替换不能当作严格输入契约。
- Go HTTP：[客户端与请求context](https://pkg.go.dev/net/http)。Client.Timeout包含响应体读取；不跟随重定向另行配置。
- GORM：[连接配置](https://gorm.io/docs/connecting_to_the_database.html)、[SQL构造与Raw](https://gorm.io/docs/sql_builder.html)。ORM不代替授权、固定表达式与参数绑定。
- SQLite：[外键](https://www.sqlite.org/foreignkeys.html)、[聚合SUM](https://www.sqlite.org/lang_aggfunc.html)、[URI文件名](https://www.sqlite.org/uri.html)、[事务日志](https://www.sqlite.org/lockingv3.html)。SUM溢出不能改为近似浮点以掩盖金额错误。
- modernc驱动固定版本：[v1.40.1](https://pkg.go.dev/modernc.org/sqlite@v1.40.1)。驱动的_pragma参数作用在连接，和手工只给某一连接执行PRAGMA不同。
- 文件锁：[flock v0.8.1](https://pkg.go.dev/github.com/gofrs/flock@v0.8.1)。共享/独占锁只协调遵守相同协议的程序，不提供抵御同账户任意改文件的能力。

## 许可与分发

课程代码、讲义和订单/退款标签为教学内容；数据为合成，不包含客户资料。未使用外部图片、图纸、合同或模型权重。第三方依赖按各模块LICENSE/NOTICE使用；Go标准库按Go发行版LICENSE/PATENTS使用。

Gin/GORM/UUID等依赖与SQLite实现的许可不能仅凭“SQLite公共领域”概括。pure-Go转换代码、运行时、方言和锁库都有自己的许可。分发二进制或模块副本时，从固定版本模块目录保留相应法律文件；使用`go list -m -json all`定位Dir。网络模块下载的go.sum校验是完整性证据，不是授权证明。
