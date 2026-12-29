# #131 私有文件存储与接入

实现依据为 GitHub main `280408a` 的详细设计 §1.8、现有 `000003_submissions` 迁移、`readAuthorizedWorkFile` 契约及 IT-03。本目录实现文件适配器、真实 PostgreSQL 元数据及引用保护、M1 作者下载策略、启动与周期清理。服务已挂载受会话保护的 `GET /api/work-versions/{versionId}/file`。

## 给 #136 和修订构件的调用方式

```go
// pool 是应用级 pgxpool.Pool；store 在服务启动时打开并由应用关闭。
filesDB := storage.NewPostgres(pool)
file, err := filesDB.Save(ctx, store, originalName, fileReader, storage.Limits{
    MaxBytes: maxBytesFromCurrentRequirement,
    AllowedExtensions: extensionsFromCurrentRequirement,
})
if err != nil {
    status, code := storage.UploadError(err)
    // 返回错误；不要创建提交版本或成功回执。
    _ = status
    _ = code
    return err
}
// file.Key / Bytes / Digest / MediaType 已在 stored_files 注册。
// #136 接下来在自己的短事务中复核权限、要求版本、截止与幂等性，
// 写 work_versions、当前版本及回执。不要再次 INSERT stored_files。
// 文件存储不创建提交、版本、回执，也不实现 #136 的交稿页面。
```

生产调用使用 `Postgres.Save`，不要直接把低层 `Stage/Promote` 当成数据库已保存。它在上传前为随机临时键和最终键取得 PostgreSQL 会话锁，流式上传期间不持有数据库事务；文件校验完毕后才在短事务中转存并登记元数据。上传与清理共用锁名空间，多 API 进程也会互斥。上传占用一个池连接，HTTP 层应设置报文大小、读取时限及并发上限。

`Stage` 校验扩展名、实际内容和实际字节数，失败移除本次临时文件。大小等于上限允许，超出映射 413，类型错误映射 415。当前已有识别器覆盖 UTF-8 纯文本和 PDF；PDF 仅检查签名，不代表完整结构检查或恶意内容扫描。其他格式仍需对应识别器和测试，不能将此实现子集改写成新的作业业务规则。

`Promote` 在同一卷移动到不可变随机键；`Open/Exists` 只供可信业务服务使用。客户端只能用作品版本 ID 请求下载，不能提供文件键。保存失败返回空结果和错误，可能已落盘的对象留给后续核对清理。

提交或修订事务失败后，先结束该事务，再调用 `store.Discard(ctx, file.Key, filesDB)`；事务结果未知时保留文件，交给后续扫描复查。不得在业务事务内调用清理，也不得复用本模块已经退役的对象键。修订表接入时须以外键引用 `stored_files`。

## 清理如何保护已有作品

`Postgres.WithUnreferenced` 在事务内锁住对象键，检查 `work_versions`，并尝试删除未引用的元数据。外键会阻止删除已被其他版本引用、或另一事务正在创建引用的元数据。仅在元数据退役明确提交成功后执行文件删除；此后迟到的版本写入会被外键拒绝。

这避免了“先查无引用、再删文件”期间插入新引用，也避免了“文件删掉后事务回滚恢复元数据”。提交结果未知、引用查询失败或数据库不可用时都保留文件；文件删除失败时，下轮继续核对并重试。其他表上的真实外键同样保护对象，无需复制引用登记。

服务在启动和周期触发时调用 `Cleanup`，只扫描超过保留期且名称符合服务端键格式的对象。配置示例已加入 `.env.example` 和 Compose：

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `STORAGE_DIR` | Compose 为 `/data/files` | 必须是存在且可读写的私有卷，服务不会用缺失挂载点替代真实卷 |
| `STORAGE_RETENTION` | `24h` | 未引用对象的最短保留期 |
| `STORAGE_CLEANUP_INTERVAL` | `1h` | 启动扫描后的重查间隔 |
| `STORAGE_CLEANUP_TIMEOUT` | `30s` | 每轮扫描超时 |

三个时长都使用 Go duration 格式且必须为正值。清理失败会记录脱敏日志并在下轮重试。退出时停止扫描并等待请求结束，再关闭文件卷与数据库池。

## 下载权限与当前边界

`WithWorkFiles(store, access)` 把下载端点接入已有 `ordinaryOnly` 中间件：解析真实 SESSION、拒绝过期/撤销会话和首次改密受限会话。`WorkFileAccess` 从该会话取得账号 ID，按版本反查提交、作业、真实课程成员和作者关系；每次重新核验账号启用、成员有效及学生角色，不使用会话中的缓存课程权限。

下载使用匿名文件名、正确 Content-Type、`Cache-Control: private, no-store` 和 `nosniff`。缺失或不可读对象返回 503，不产生空文件成功响应；日志只包含生成的请求号和版本号。私有卷仅由 API 挂载，Web 不提供静态文件路径。

GitHub #132 尚未完成，评阅任务及修订表也尚未合入 M1。当前生产策略允许作者本人读取历史版本，其他学生、外班账号及没有已实现范围策略的教学人员均被拒绝。`WorkFileAccess` / `ReadPolicy` 是后续按任务封存稿和已提交修订范围授权的接入点；不能用“是教师/助教”替代具体权限。#132 接入后的授权联调与独立人工验收仍须完成，不据此关闭 #131。

## 测试与验证

Go 1.25.5、PostgreSQL 17。除文件适配器单测外，新增真实数据库测试 `TestStoragePostgres`，使用随机独立数据库和临时目录；仅在 `YANGAI_DB_INTEGRATION=1` 且 `PGDATABASE` 以 `_test` 结尾时运行，不迁移或重置现有业务库。

```powershell
go test ./...
go vet ./...
go build ./...
# 指向专用 PostgreSQL 测试实例；PGHOST/PGPORT/PGUSER/PGPASSWORD 按本机配置。
$env:PGDATABASE = 'yangai_test'
$env:YANGAI_DB_INTEGRATION = '1'
go test -count=1 -timeout 120s -coverprofile=storage.coverage.out -v ./internal/storage
go tool cover -func=storage.coverage.out
```

真实数据库测试覆盖：本人原字节下载、同班/外班/教师越权拒绝、账号停用、成员撤销、首次改密限制、退出后会话失效、文件缺失 503；写盘后元数据失败、换稿事务及回执一起回滚且原稿仍有效；未提交外键引用阻止清理、已退役对象拒绝迟到引用、独立 Store 实例之间的上传锁、数据库不可用后保留与重试、注入已提交/已回滚两种未知提交结果、其他表外键保护。既有单测覆盖 413/415、写盘故障、路径边界及安全清理。

CI 的 Compose 作业已增加 Linux 存储测试二进制执行、结果检查和覆盖率产物，避免仅运行跳过数据库测试的单测。Windows 真实数据库测试语句覆盖率为 80.3%；具体实测与未测项见 `VERIFICATION.md`。

## 文档核对与 AI 声明

沿用 GitHub main 详细设计 §1.8、课程/提交约束和既有文件接口；不修改 SRS、分析模型、概要设计、OpenAPI、数据库迁移或其他组员的正式文档。新增内容为实现、测试、CI 和模块调用说明。#136 继续负责业务权限复核、提交版本和回执，#132 继续负责统一权限服务。

Codex 辅助起草本目录代码、接入与测试，初稿约 100%，并执行自动检查及数据库验证。负责人关键模块核对、指定非作者评审、客户视角成员亲自编写验收用例和验收结论尚未记录；自动测试不替代这些人工作业。
