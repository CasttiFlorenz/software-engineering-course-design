# 研改 M1 数据库初始化

对应 [#128](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/128) 和 [详细设计 §1.2 至 §1.9](../docs/05-detailed-design/detailed-design.md#components)。以下命令在仓库根目录用 PowerShell 7.1+ 执行，需 Go 1.25+、PostgreSQL 17 和同版本客户端工具。每步检查退出码，出错先停止。

采用 [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142) 已合并的[账号数据字典 v1.1](../docs/04-high-level-design/high-level-design.md#identity) 和 [OpenAPI 0.2.0](../docs/04-high-level-design/api/openapi.yaml)。`migrate` 建表，`init` 只预置教师和课程，`seed-test` 只给独立测试库加载虚构数据。登录与首次改密由 #130 接入，成员录入、重置和个人中心分别见 #135、#133。

## 1. 启动独立的本机数据库

已有 PostgreSQL 时设置相应的 `PGHOST`、`PGPORT`、`PGUSER`、`PGDATABASE` 和数据库凭据，跳过 Compose。命令读取进程环境变量，不自动载入 `.env`。下例在独立 Compose 项目中演练，额外端口只绑定回环地址。首次启动时自行指定数据库密码，复用已有卷时使用原密码。

```powershell
$env:PGHOST = '127.0.0.1'
$env:PGPORT = '15432'
$env:PGUSER = $env:POSTGRES_USER = 'yangai'
$env:PGDATABASE = $env:POSTGRES_DB = 'yangai'
$env:PGPASSWORD = $env:POSTGRES_PASSWORD = Read-Host '本机 PostgreSQL 密码' -MaskInput
docker compose -p yangai-m1-local -f compose.yaml -f migrations/compose.local.yaml up -d --wait db
psql -X -v ON_ERROR_STOP=1 -c 'SELECT current_database(), current_user;'
```

## 2. 空库迁移和正式初始化

`migrate` 按编号在一个事务中执行脚本，在 `schema_migrations` 记录版本、校验值和时间。重复执行跳过原脚本，校验值变化会中止。已合入的迁移通过新的编号修正，保留配对的 `.up.sql` 与 `.down.sql`。

这是主分支首批业务迁移，适用于新库。使用过 #142 审批前草稿的测试库请另建空库。遇到同名旧表或校验值冲突时停止，勿清空版本记录强行重放。存在历史数据时先备份，按[存量身份核对规则](../docs/04-high-level-design/high-level-design.md#identity)确认账号、课程、作品和回执的映射。同号异人、孤立引用等冲突需人工解决，命令不会自动合并旧账号。

```powershell
go run ./cmd/db migrate
psql -X -c 'SELECT version, applied_at FROM schema_migrations ORDER BY version;'
$env:YANGAI_TEACHER_LOGIN = Read-Host '教师工号（保留前导零）'
$env:YANGAI_TEACHER_NAME = Read-Host '教师姓名'
$env:YANGAI_COURSE_CODE = Read-Host '教学班编号'
$env:YANGAI_COURSE_NAME = Read-Host '课程名'
$env:YANGAI_TEACHER_PASSWORD = Read-Host '预置教师临时密码' -MaskInput
try { go run ./cmd/db init } finally { Remove-Item Env:YANGAI_TEACHER_PASSWORD }
psql -X -c 'SELECT role, active, can_manage_assignments, count(*) FROM course_members GROUP BY 1,2,3;'
```

应只有一名有效教师，具备作业管理权限。首次写入使用 bcrypt，临时密码不能为空或超过 72 字节。新建账号均要求首次改密。相同工号、姓名和课程编号重跑不重置凭据、角色或启用状态。已有其他数据且没有匹配的教师关系时拒绝初始化。登录接口接入后，首次登录完成改密再进入课程。

## 3. 单独导入测试数据

仅在独立的本机测试库执行。库名须以 `_test` 结尾。在一个新空库中，`init` 和 `seed-test` 选其一。下面的 `createdb` 和密码生成只执行一次，复用测试库时直接跳到 `seed-test`。生成的各账号口令只保留在当前终端的同名环境变量中，按需私下保管，勿提交、打印或截图。重跑导入不会更换已存密码。

```powershell
createdb yangai_test
$env:PGDATABASE = 'yangai_test'
go run ./cmd/db migrate
foreach ($id in 'T','H','J','A','B','C','D','E','X') {
    [Environment]::SetEnvironmentVariable("YANGAI_TEST_PASSWORD_$id", [guid]::NewGuid().ToString('N'))
}
go run ./cmd/db seed-test
go run ./cmd/db seed-test
psql -X -c 'SELECT count(*) AS accounts FROM accounts;'
psql -X -c 'SELECT c.code,m.role,count(*) FROM course_members m JOIN courses c ON c.id=m.course_id GROUP BY 1,2 ORDER BY 1,2;'
psql -X -c 'SELECT r.assignment_id,r.id AS requirement_id,r.version_no,r.title,a.login FROM assignment_requirement_versions r JOIN assignment_qa_staff s USING (assignment_id) JOIN course_members m ON m.id=s.member_id JOIN accounts a ON a.id=m.account_id ORDER BY 1,5;'
```

首次导入要求 9 个独立的临时密码。空库连续导入两次后应有 9 个账号、9 条成员关系、2 份已发布作业。M1 班有教师 T、助教 H 和 J、学生 A 至 E。X 仅在 M1-X 班。作业甲可由 T、H 答疑，作业乙仅 T 可答疑。均为 V1，允许替换，提交 PDF，上限 10 MiB，截止时间为首次导入后 7 天。再次执行不会延长期限、重设已修改的密码或恢复被撤销的授权。业务查询使用实际返回的 ID。

## 4. 联调字段

| 迁移 | 下游写入与查询 |
| --- | --- |
| `000001` | `accounts.login` 为唯一文本，`name` 必填，`must_change` 默认真。写会话时显式传入 `restricted`，只存令牌摘要。通过 `course_members(course_id, account_id)` 取得成员 ID 和权限。同一账号在不同班级可有不同角色。 |
| `000002` | 作业先写 `draft_content`，发布时追加要求、格式、维度，清空草稿并设置 `current_requirement_version_id`。答疑权限查 `assignment_qa_staff`。答复按问题保存版本，只有一条当前答复，指定名单随答复版本保存。 |
| `000003` | `stored_files` 登记私有键、大小、媒体类型和摘要。交稿时写入 `work_versions.assignment_id` 和当时的 `requirement_version_id`。回执引用作品版本，当前稿和封存稿必须属于该提交。重复请求按账号、方法、资源和请求键隔离。 |
| `000004` | 账号激活阶段及新旧邮箱验证码的分组。 |
| `000005` | `assignment_qa_grant_audit` 记录作业答疑权的实际授权和撤销。权限仍存于 `assignment_qa_staff`。 |

账号服务须检查账号启用、会话未撤销且未到期。`restricted` 或 `must_change` 为真时只能查会话、改密和退出。改密时在一个事务内更新密码哈希、清除首次标记、撤销旧会话并签发新会话。教师重置时恢复首次标记并撤销旧会话及未完成的验证。

邮箱验证由 `000001` 建表。按账号加锁，先置旧请求的 `invalidated_at`（包括已过期但未消费的行），再写 `email_verifications`。一个账号至多一条未失效且未消费的请求。发送受理后写 `accepted_at`。服务层复核账号、目标地址、最新请求、频率、尝试上限、摘要和有效期。仅在到期前消费成功时，在同一事务中更新 `consumed_at`、`accounts.email` 和 `email_verified_at`。临时密码、令牌和验证码明文不得进入数据库、日志或重放记录。

写入带 `course_id` 的关联表时用目标作业所属课程，复合外键校验同班归属。角色、授权、发布时间、截止、封存和幂等重放仍由相关服务在事务中检查。M1 仅保存正式交稿，后续修订草稿另作迁移。数据库不保存文件内容。

## 5. 备份与恢复

先暂停写入，记录当前库名和对应应用版本。备份放在仓库外的受限目录，保管好其中的账号哈希和业务数据。下例通过新空库验证恢复，不覆盖原库。使用真实作品时还须恢复同批次私有文件卷，并按文件摘要核对实际内容。

```powershell
$source = $env:PGDATABASE
$stamp = Get-Date -Format 'yyyyMMddHHmmss'
$backup = Join-Path $HOME "yangai-$stamp.dump"
$target = "yangai_restore_$stamp"
pg_dump -Fc -f $backup -d $source
createdb $target
pg_restore --exit-on-error --single-transaction --no-owner -d $target $backup
$query = @'
SELECT r.id AS receipt, w.id AS work, w.version_no, w.requirement_version_id,
       s.current_version_id, s.sealed_version_id, f.digest
FROM submission_receipts r
JOIN work_versions w ON w.id=r.work_version_id
JOIN submission_records s ON s.id=w.submission_record_id
JOIN stored_files f ON f.storage_key=w.storage_key
ORDER BY r.id LIMIT 5;
'@
psql -X -v ON_ERROR_STOP=1 -d $source -c $query
psql -X -v ON_ERROR_STOP=1 -d $target -c $query
```

逐列比对同一回执的数据，检查迁移版本和文件可读性后再切换。导入名单本身不生成交稿，空结果不能证明恢复有效。下节集成测试会写入一份带回执和封存引用的样本再恢复。配对的回退脚本按版本降序执行，须在同一事务中删除对应的 `schema_migrations` 记录，见 [testRollback](../cmd/db/postgres_test.go)。回退脚本仅在一次性测试库验证，已有业务数据时使用备份恢复。

## 6. 自动验证

普通 Go 测试覆盖账号缺失、空白、重复和前导零。集成测试需要独立 PostgreSQL 实例中的测试库、建库权限及 PATH 中的 `pg_dump` 和 `pg_restore`。它用随机名创建临时数据库，结束时只清理自己创建的库。未显式开启时会跳过集成测试。

```powershell
go test ./...
go vet ./...
go build ./...
$env:PGDATABASE = 'yangai_test'
$env:YANGAI_DB_INTEGRATION = '1'
try {
    go test -count=1 -v '-coverpkg=./cmd/db,./migrations' '-coverprofile=coverage.out' ./cmd/db
} finally {
    Remove-Item Env:YANGAI_DB_INTEGRATION
}
go tool cover '-func=coverage.out'
```

验证覆盖 IT-08、IT-12、IT-13 的数据库部分。检查迁移失败回滚、正式与测试数据隔离、重复导入、撤权保持、同号异名、停用本课保留他课及历史提交、会话限制字段、邮箱与验证时间成对更新、未受理或到期时消费失败、跨作业引用、回执唯一、要求更正后原回执的备份恢复、逆序回退与重建。HTTP 登录和鉴权、模拟邮件及并发确认、截止补扫、实际文件卷恢复由相关功能接入后另验。

使用第 1 节的 Compose 项目时，结束后可执行 `docker compose -p yangai-m1-local -f compose.yaml -f migrations/compose.local.yaml down` 保留卷，再关闭本终端。
