# 统一 API 契约（OD-04 / OD-05）

[总入口](openapi.yaml) · [作业、答疑与交稿](course-submission.yaml) · [互评、补派与修订](review-revision.yaml) · [SRS](../../requirements/SRS.md#uc-10)

本目录是设计契约，后端目前只有工程骨架，接口尚未实现。关联 #107、#106；由 StellarX12 负责汇总。采用 OpenAPI 3.0.3，三个 YAML 都可被工具解析。总入口使用 Path Item 外部引用，组件引用保留在各自源文件上下文，避免合并时重名或错误解析。

## 共享约定

| 项目 | 两个模块采用的约定 |
| --- | --- |
| 认证 | 同源 `SESSION` Cookie，HttpOnly、SameSite，生产 HTTPS 使用 Secure；写请求校验 Origin。身份始终从会话推导，不接受请求中的角色或成员 ID 作为授权依据。 |
| 角色 | 教师限负责课程；助教的答疑、互评管理、身份查询、修订查看、私有讨论权限分别检查，不能相互推导。每次列表、详情、文件请求及幂等重放重新鉴权。 |
| 错误 | `{code, message, details?}`，共用 course-submission 的 Error。400 参数/业务校验，401 未登录，403 已登录无权，404 不存在或不可见，409 状态/版本/幂等冲突，413 文件过大，415 类型不支持，500 写入失败，503 文件暂不可读。错误明细不得含他人身份、正文或受限文件地址。 |
| 时间 | RFC 3339 UTC，页面按作业 timezone 展示。以服务器保存成功时间判定，等于截止时间即关闭。交稿、评阅、反馈公开、讨论关闭、修订窗口分别校验。修订窗口由作业配置服务提供，本任务不另定义管理接口。 |
| 标识 | 正 int64 ID，int32 版本号，定位从 1 起算；前端须使用无损 JSON 解析/序列化，不能通过 JavaScript Number 舍入 ID。公开学生数据使用匿名标识，成员主键不兼作匿名昵称。 |
| 文件 | `multipart/form-data`，文件字段 `file`，按作业允许格式及字节上限校验。大小等于上限允许。文件存储失败或事务失败不产生有效版本；临时文件由清理任务回收。通过受鉴权文件接口读取，无公开存储路径。 |
| 幂等 | 声明 Idempotency-Key 的操作必传 1～64 字符键。按主体、方法、资源隔离，绑定规范化参数和文件内容摘要；成功重放保留原响应及状态码（含 201/202）。同键异参 409；事务失败不记为成功。同轮发布使用轮次唯一约束，即使用不同键也只能生成一套任务。 |
| 数组 | 无结果返回 `[]`，不以 404 表示空列表。作者反馈可按 `criterionId` 在客户端分组，无分页设计时返回当前作业全部可见记录。 |

学生读取对方任务、反馈、讨论和文件时，不返回姓名、学号、成员 ID、邮箱、原始文件名、存储路径、操作者或身份审计字段。作品 ID、席位和任务 ID 只用于受控资源访问，每次读取都要鉴权。系统生成的下载名使用匿名作品编号；文件内部署名仍须在交稿前提醒作者检查。教师/助教查身份必须走独立查询入口，先落审计再返回身份。

反馈按 `feedbackReleaseAt` 由服务端发布器释放。尚未到时作者列表为空；发布器与迟交决定使用“轮次 → 席位”的相同锁顺序。发布动作不另开放绕过时间的管理接口。

## 来源与集成范围

OD-04 集成快照来自 [PR #110](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/110)，源提交 `d609213fd3432a0452a899e649b2d2b2c8de23fe`。本分支将其纳入总入口，并做如下对齐，供原负责人评审；未声称原 PR 已合并：

- 沿用 Cookie、错误体、UTC、整数 ID、multipart 及幂等约定；明确成功重放保留首次状态码。
- 将作品版本 ID 补入历史及回执，封存后返回 sealedVersionId，以便跨模块准确引用。`fileName`、`fileSize` 对应 OD-02 的 `file_name`、`file_size`。
- 按 [OD-02 PR #111](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/111) 统一要求 V1=9001/维度7001，V2=9002/维度7002；V1 截止 12 月15日，V2 为12月20日。文件大小上限必须为正数。
- 指定答复名单须包含提问者，且全部为有作业访问权的本班有效学生；学生读取时省略名单。旧非当前答复直链不向学生开放。
- 保留 OD-04 的“提问者选择公开问题”和“答复更正保留历史”设计；属于原 PR 的评审项，不在这里宣称需求已变更。

OD-03 参考 [PR #109](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) 的轮次、席位、任务、有效结果及修订模型。表字段映射：

| API 字段 | 数据模型含义 |
| --- | --- |
| roundId / requirementVersionId | review_rounds.id / requirement_version_id，发布时冻结评价口径 |
| slotId / taskId | review_slots.id / review_tasks.id，补派创建同席位新代次任务 |
| sealedVersionId | review_slots.sealed_version_id → work_versions.id，所有原评语定位使用此 ID |
| feedbackId / isEffective | review_feedback.id / 由 review_slot_results 的选择推导 |
| revisionVersionId | revision_versions.work_version_id → work_versions.id，独立于封存稿 |
| baseSealedVersionId | revision_versions.base_sealed_version_id，必须属于同一提交 |
| response.feedbackId + revisionVersionId | revision_responses 的唯一业务键；新定位相对于所选修订版 |

同一任务可以有多条维度意见；有效评阅份数按席位结果计算，不能按意见条数求和。实现时 OD-03 的 feedback_id 作为该任务本次结果的代表意见，读取该结果时应聚合同一任务已提交的意见；这一聚合方式需与 OD-03 负责人核对，不能只展示代表意见而丢失其他意见。

## 用例覆盖

| 用例 | operationId |
| --- | --- |
| UC-10 | checkReviewCount |
| UC-11 | publishReviewRound |
| UC-12 | listMyReviewTasks、getMyReviewTask、readAuthorizedWorkFile |
| UC-13 | queryReviewIdentity |
| UC-14 | submitReviewFeedback |
| UC-15 | listAuthorFeedback、getFeedback、readAuthorizedWorkFile |
| UC-16、17 | listFeedbackMessages、postFeedbackMessage |
| UC-18 | listMissingReviews |
| UC-19 | reassignReviewSlot、listReassignments、listLateFeedback、decideLateFeedback、getNotificationDelivery、retryNotificationDelivery |
| UC-20 | saveRevisionResponse、getRevisionDetail |
| UC-21 | uploadRevisionDraft、submitRevision、listRevisionVersions |
| UC-22 | getRevisionDetail、listRevisionVersions、readAuthorizedWorkFile |
| UC-23 | compareRevision、listRevisionVersions、readAuthorizedWorkFile |

UC-01 至 UC-09 保留在 OD-04 文件中；全部操作均带 FR/UC 追溯扩展。

## 从发布互评到作者修订的静态走查

以下为虚构数据的契约示例，尚非运行中的端到端验证。完整请求/响应示例位于 YAML。

1. 作业101最后一版要求为9002、维度7002；作者提交501以作品版本601（展示号V2）封存。教师在12月21日 PUT `/api/assignments/101/review-check`，每稿2评、4名有效提交者，上限3，`valid=true`。仅2人时返回上限1及 `valid=false`，不产生任务。
2. POST `/api/assignments/101/review-publication` 带幂等键，返回轮次801、要求9002及8项任务。不同键并发重发仍得到同轮8项，候选名单变为2人则409，全部任务不发布。
3. 评阅人从本人列表取得任务1001、席位901和匿名版本601；12月22日到期前提交维度7002、第3页的意见1101。空白正文、错误维度/页码为400且不新增意见；其他学生直接读取任务或文件被拒。
4. 12月23日00:00Z反馈公开后，作者读取意见1101，仍定位601第3页。作者追问、对应评阅人回复；其他评阅人不能读取或回复，讨论截止后409。
5. 作者上传新稿形成602（V3）草稿，明确引用封存稿601。为1101 PUT回应，采纳并定位602第4页，再 POST submit。确认后文件与回应固定，回执及封存稿601不变；上传失败、窗口关闭或位置校验失败保留原有效版本。未回应意见列出，允许提交，不自动判失败。
6. 教师或获修订查看权限助教选择602，按1101查看原文、理由、新位置及另获权限的讨论；比较接口指定 baseVersionId=601。纯文本标增改删，PDF并排；不支持格式返回两版文件及定位。读取失败503，不能显示为“无差异”。

另一个补派场景：席位901的原任务1001到期缺评，授权者补派生成1002和日志1401。1002完成后有效结果1102；1001迟交生成1103（late_pending），有效数仍为1。采纳1103时带 expectedEffectiveFeedbackId=1102，在同一结果行切换，旧意见及补派历史保留；并发替换导致预期失效则409，绝不累计成两份。邮件失败仅使1401投递记录 failed，1002仍在站内；重试不创建新任务。

## 待概要设计评审的建议规则

下列是使契约可实现的设计建议，未代替五人评审，也未虚构评审结论：

- **替补截止时间**：请求显式传 replacementDueAt，须晚于保存成功时间；与原任务分别保存。补派不自动延长讨论或修订窗口，必要的作业阶段调整需另经教师确认。负责人：OD-03/OD-05，与 OD-06 一同评审。
- **公开结果切换**：采纳迟交时仅切换席位有效选择。旧公开反馈继续可读、isEffective=false，原讨论和修订回应保留；新结果已到发布时间则立即公开。有效任务判定也随席位结果切换：失效评阅人不能继续回复，但可读本人历史串。本接口不额外发送“结果切换”邮件，站内通过有效标记体现；邮件待办仍只针对任务分配。负责人：OD-03/OD-05。
- **一份评阅含多条意见**：任务的意见整体随代表结果选择与发布，迟交决定也作用于同一任务的整份结果；不允许同任务不同意见分别计数或交叉采纳。代表反馈 ID、任务及全部意见在同一事务核验。负责人：OD-03/OD-05，须在数据模型评审中确认此聚合约束。

## 验证

在仓库根目录执行：

```powershell
npx --yes @apidevtools/swagger-cli validate docs/design/api/course-submission.yaml
npx --yes @apidevtools/swagger-cli validate docs/design/api/review-revision.yaml
npx --yes @apidevtools/swagger-cli validate docs/design/api/openapi.yaml
python scripts/validate_api_examples.py
```

Python 校验需要 PyYAML、jsonschema。脚本校验跨文件示例、唯一 operationId 和 UC-01～23 覆盖；契约工具不能证明权限、事务或邮件行为已实现。AI 辅助整理契约与静态检查，提交者及接口/数据模型负责人仍需核对业务语义。

本次静态检查：总计41个操作、234个示例、UC-01至23的追溯和跨文件引用通过。Redocly 默认推荐规则检查为 valid，保留1个 info-license 警告，因仓库未声明许可证而未擅自添加。仓库要求的 `go test ./...`、`go vet ./...`、`go build ./...` 已尝试，本机没有可用的 `go` 命令，未能执行；本次无 Go、前端或数据库迁移变更。
