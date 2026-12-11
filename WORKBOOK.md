# 八个业务练习与完整参考答案

最终源码目录运行：

```text
go test -count=1 -run TestExercise .
```

八个测试入口在exercises_test.go。它们在独立临时数据中运行，不修改服务保留的数据库；复用的函数仍执行真实SQL、事件和恢复。先写预期结果，再读断言，不只看通过。

## 1. 复合外键保护什么

beta/A2不存在，alpha/A2存在。TestExercise1CompositeForeignKey调用storage_test.go的完整事务：新增beta退款引用A2应失败，Rollback后退款仍5行。答案要解释租户/编号的组合是关系键；按裸编号查存在会放过错误对象。普通销售连接的写入也必须被只读模式拒绝。

## 2. 额外字段为什么不直接忽略

TestExercise2SQLAndIdentityAreNotPlanFields把合法计划分别添加tenant和sql，ParsePlan必须invalid_plan。删字段继续查会让调用者误以为其限制已经生效。limit=true、1.0、null、51等由plan_test.go另行验证，不允许进SQL。

## 3. DISTINCT会漏哪笔订单

TestExercise3DistinctDropsEqualOrders插入alpha/A5，11月1日金额10000分。SUM(DISTINCT amount_cents)只得到10000，正确净额是18500。测试用同一临时库运行两种查询；退款预聚合不能被金额去重代替。

## 4. 返回一组不代表有权看所有组

TestExercise4LimitDoesNotExpandPermission调用query_test.go完整路径：alpha分析员按地区limit=1，返回华东28500且truncated=true；华东身份指定华南被拒绝；无订单时分组为空数组、不分组为总计0。limit不扩大权限，也不限制扫描行数。

## 5. 合法结构怎样产生错误答案

wrongMetric是明确标识的教学替身，不是模型效果实验。TestExercise5ValidPlanCanMisunderstandQuestion问净额却返回gross_sales计划，结构检查通过，得到30000而不是28500。答案要区分Schema、权限与语义；后者需要预先标注的数据评价，不能靠结构验证解决。

## 6. 事件写入失败后还能返回金额吗

TestExercise6AuditFailureWithholdsAnswer调用service_test.go：原身份读到事件，同租户其他身份not_found；删除临时事件表后Ask返回audit_unavailable且无rows。事件摘要不是加密，也不能把“尝试记日志”当作“持久记录成功”。这是只读业务查询，不构成跨库付款事务。

## 7. 扩展标签时原分母不能消失

TestExercise7NewLabelRetainsOldSeventeen保留原17例，新增华东身份查华北的forbidden标签，得到18/18。随后故意把第一例金额改错，得到17/18。报告仍保留18例、期望/实际和数据摘要。新集有新名称；原cases.v1.json不改。

## 8. 恢复的是旧记录，还是刚生成的新记录

TestExercise8RestoreKeepsOldEventsAndSupportsNewQueries调用snapshot_test.go：先持久化事件，运行中快照被文件锁拒绝；Close后快照、恢复到新目录；原身份读取旧request_id，再发新查询。源事件库摘要保持不变，已有目标拒绝覆盖。另一条TestSnapshotTamperRejectedBeforeTargetExists验证篡改在创建目标前失败。

每题3分：解释业务不变量1分，运行成功和拒绝路径1分，说明失败后数据变化或不变化1分。总24分至少20分，并且权限、金额与恢复三题不能缺失。失败时保留错误码与断言位置；不要关掉断言、改旧标签或无限延长期限换通过。
