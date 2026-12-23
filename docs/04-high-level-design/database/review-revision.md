# 研改 - 互评、补派与修订数据模型

> 设计过程材料，随概要设计维护，不单独定稿。

本文保留互评领域的设计细节。跨模块引用以[概要设计规约](../high-level-design.md#section-3)为准，字段差异在首轮迁移前核对。

依据 [CL-03](../../03-analysis/models/classes/class-cl-03.puml)、[CL-04](../../03-analysis/models/classes/analysis-class-diagram.puml) 和 [SRS v1.0 的 UC-10 至 UC-23](../../02-requirements/SRS.md#uc-10)。本页定义 PostgreSQL 17 的概要设计及约束。[总 ER 图](er-draft.md)列出跨模块外键和 OD-02 的待对齐接口。

## 1. 表与字段

下列字段默认非空，标注 `?` 的字段可空。ID 统一以 OD-02 最终选定的类型为准。时间使用 `timestamptz`，定位序号从 1 开始。历史外键限制删除，已引用的版本、任务和意见保留。

| 表 | 主外键及字段 | 约束与用途 |
| --- | --- | --- |
| `review_rounds` | `id` PK；`assignment_id` FK → `assignments.id`；`requirement_version_id` FK → `assignment_requirement_versions.id`；`target_per_work`、`review_due_at`、`feedback_release_at`、`discussion_close_at`、`published_at?` | `UNIQUE(assignment_id)` 表示首版每项作业至多一轮；`CHECK(target_per_work > 0)`。要求版本冻结本轮可选维度。发布前 `published_at` 为空。 |
| `review_slots` | `id` PK；`round_id` FK → `review_rounds.id`；`sealed_version_id` FK → `work_versions.id`；`slot_no` | `UNIQUE(round_id, sealed_version_id, slot_no)`；`CHECK(slot_no > 0)`。席位是某份封存稿需要的一份有效结果。 |
| `review_tasks` | `id` PK；`slot_id` FK → `review_slots.id`；`reviewer_member_id` FK → `course_members.id`；`generation`、`status`、`assigned_at`、`due_at` | `UNIQUE(slot_id, generation)`；代次从 1 开始，1 是原任务。状态域为 `pending/completed/overdue/replaced`。`slot_id` 在 `status <> 'replaced'` 时部分唯一，锁定同席位至多一个当前任务。任务单独保存截止时间，必须晚于分配时间。 |
| `review_feedback` | `id` PK；`task_id` FK → `review_tasks.id`；`criterion_id` FK → `evaluation_criteria.id`；`request_key`、`body`、`scope`、`submitted_at`、`published_at?`、`disposition`、`decided_by_member_id?` FK → `course_members.id`、`decided_at?` | `UNIQUE(task_id, request_key)` 防重试重复写入。正文不得为空白；范围为 `whole/located`；处置为 `normal/late_pending/late_accepted/late_discarded`，仅已作决定的迟交记录填写决定人和时间。封存稿经任务、席位取得。 |
| `review_feedback_locations` | `feedback_id` PK/FK → `review_feedback.id`；`location_kind`、`position_no`、`excerpt?` | 每条意见至多一个位置。类型为 `paragraph/pdf_page`，位置大于零。摘录保留在原稿定位不可用时仍可展示的上下文。 |
| `review_slot_results` | `slot_id` PK/FK → `review_slots.id`；`feedback_id` UNIQUE/FK → `review_feedback.id`；`selected_at` | 有效数只按本表计。一个席位可以暂无结果，最多选一条。同一反馈也只能填一个席位。结果必须来自该席位历次任务之一。 |
| `review_discussion_messages` | `id` PK；`feedback_id` FK → `review_feedback.id`；`sender_member_id` FK → `course_members.id`；`sender_alias`、`kind`、`body`、`sent_at`、`reply_to_id?` | 按反馈聚合成讨论串。`UNIQUE(feedback_id, id)` 供复合 FK `(feedback_id, reply_to_id)` 引用同串消息。追问无回复目标，回复须有目标，正文非空白。 |
| `review_reassignments` | `id` PK；`replaced_task_id` UNIQUE/FK、`replacement_task_id` UNIQUE/FK → `review_tasks.id`；`operator_member_id` FK → `course_members.id`；`reassigned_at` | 两个任务不可相同。一次补派只追加一条记录，原评阅人从被替换任务追溯。 |
| `review_notification_deliveries` | `reassignment_id` PK/FK → `review_reassignments.id`；`status`、`attempt_count`、`next_attempt_at?`、`last_attempt_at?`、`lease_until?`、`last_error_code?` | 每次补派只建一条邮件待办。状态为 `pending/sending/sent/failed`，尝试次数非负；锁定投递记录后认领或重试。 |
| `review_identity_audits` | `id` PK；`queried_by_member_id` FK → `course_members.id`；`sealed_version_id` FK → `work_versions.id`；`task_id?` FK → `review_tasks.id`；`queried_at` | 可核查整份封存稿，也可核查某项具体任务。记录授权查询，不用于学生端展示。 |
| `revision_versions` | `work_version_id` PK/FK → `work_versions.id`；`base_sealed_version_id` FK → `work_versions.id` | 一个通用作品版本至多有一条修订扩展记录。新旧版本 ID 不同且属于同一提交记录。文件、版本号和提交状态沿用通用版本。 |
| `revision_responses` | `id` PK；`revision_version_id` FK → `revision_versions.work_version_id`；`feedback_id` FK → `review_feedback.id`；`adoption`、`reason`、`deletion_note?` | `UNIQUE(revision_version_id, feedback_id)`，每个修订版对同一意见至多一条回应。采纳状态为 `accepted/partial/not_adopted`，理由非空白。 |
| `revision_response_locations` | `response_id` PK/FK → `revision_responses.id`；`location_kind`、`position_no` | 每条回应至多一个新稿位置；类型为 `paragraph/pdf_page`，位置大于零。原段删除或暂不采纳可无定位。 |

## 2. 数据库约束与事务边界

数据库用 PK、FK、`NOT NULL`、`UNIQUE`、行内 `CHECK` 和部分唯一索引约束单行与键关系。跨行版本归属、人员权限、状态转换和配额由事务检查，避免用 `CHECK` 查询其他表。[PostgreSQL 约束](https://www.postgresql.org/docs/17/ddl-constraints.html) - [行级锁](https://www.postgresql.org/docs/17/explicit-locking.html)

| 写入场景 | 事务内检查与处理 |
| --- | --- |
| 发布互评（UC-10、UC-11） | 在 `READ COMMITTED` 事务中先锁该轮配置，再读取封存名单与固定要求版本。核对作业、发布权限、有效提交和人数上限，逐份排除作者及重复评阅人。整批插入席位与第 1 代任务，最后写发布时间；失败整批回滚。重复发布返回已发布结果。 |
| 提交反馈及补派（UC-14、UC-18、UC-19） | 先锁轮次，再锁目标席位，按固定顺序处理多个席位。轮次锁串行化跨席位的重复评阅和评阅额度核对。提交时核对任务归属、任务截止时间和维度所在版本。局部意见与有效位置一同保存，整篇意见不写位置。补派请求带预期被替换任务 ID，重读确认仍为当前任务且确有缺评，筛除作者、已评过该稿或已达额度的候选人。原任务标记 `replaced` 后新增下一代任务（含未来的截止时间）、补派日志及邮件待办，全部一起提交。重复请求不自动替换后来的任务。 |
| 有效结果与迟交（UC-19、NFC-03） | 初次正常结果在锁内为席位建立唯一选择；自动提交流程不会覆盖已有效的选择。已替换原任务的迟交只追加 `late_pending` 意见，计数不变。授权处理时锁同一席位，校验反馈所属任务与席位一致。若决定采纳，写入或更新同一席位的 `feedback_id`，并保存处置人与时间；舍弃时不改结果。任何历史意见和补派日志均保留。已有公开反馈的切换及通知策略待评审，处置过程不删除已有关联。 |
| 发布与读取反馈（UC-12 至 UC-17） | 发布事务按相同顺序锁定轮次和席位，按配置时间释放当前已选结果，为意见写入首次发布时间。学生读取时核对作品或任务归属、发布状态和讨论范围，返回匿名标识，不暴露成员 ID、原始文件名或审计信息。发布后定位始终按席位中的封存版本读取。发起追问或回复时，检查同串、身份角色及讨论关闭时间，回复目标须为作者追问。身份核查需独立权限，查询指定任务时核对其目标封存稿后记录审计。 |
| 通知投递（NFC-06） | 补派事务提交后由投递器认领待办，在短事务内取得租约并更新尝试次数。调用邮件服务在数据库事务外进行。失败记录错误码并安排原条目重试；租约过期可重领。投递器仅能写回自己认领的尝试，防止过期任务覆盖新的投递结果。补派 ID 可作为邮件端幂等标识，是否能去重取决于邮件端能力。投递失败不撤回任务。 |
| 记录回应、确认修订（UC-20、UC-21） | 锁提交记录及本次修订草稿，核对作者、修订窗口、文件、同一提交记录和封存版本。每个回应只能引用源自该封存稿的已发布意见；修改位置只针对本版文件。文件变化导致位置无效时提示重选。确认时保存独立版本并固定该版回应；失败保留此前有效版本和已有回应。 |
| 查看验收与版本差异（UC-22、UC-23） | 验收按选定修订 ID 读取回应；依据回复的意见追溯原稿。确认初稿与修订稿属于同一提交记录，教师和获授权助教才能读取。按文件类型显示差异，定位或文件读取失败时给出降级结果。 |

共用写入服务遵循“轮次 → 席位”锁顺序。修订事务按“提交记录 → 修订版本”锁定，需要读取的封存稿和已发布意见使用不可变引用。唯一性冲突按业务键识别重试，参数不一致时返回冲突。

原任务以轮次截止时间初始化。补派可能发生在原期限之后，替补任务必须有独立的有效期限；由教师指定还是按作业规则计算，留待概要设计评审确认。

## 3. 三范式与保留的快照

- 席位、任务、补派、结果分别表达评阅名额、历史分配、换人事件和唯一计数选择。补派表不重复保存席位 ID 或原评阅人，均从任务外键取得。
- 意见指向任务，通过席位得到封存稿，不另存作业、学生或版本号。位置按意见拆表，避免整篇反馈重复或填入无关的位置。讨论串直接由意见这一稳定主键分组。
- 修订文件和元数据沿用作品版本，扩展表只存初稿引用。回应以修订版和意见为业务键，定位按回应拆表。修订位置与原文位置分别以新稿和封存稿为参照。
- 结果表同时保存席位和所选意见，席位也可由意见的任务推导。这一受控冗余以席位主键直接保证计数唯一，事务负责校验同席位。定位摘录、讨论匿名标识是有意保留的展示快照。任务截止时间保留各次分配当时的期限，尤其用于区分原任务和替补任务。投递状态和尝试次数只在投递表保存。

## 4. 走查样例

封存稿 V1 获得两个席位。席位 S1 原任务 T1 漏评，补派给 T2。补派记录同时引用 T1 和 T2，T2 提交反馈 F2 后结果表为 S1 选中 F2。T1 迟交产生 F1，待处理时有效数仍为一。授权者采纳 F1 时，在同一结果行切换选择并保留 F2 历史。另一席位不受影响。作者针对已发布的反馈 F1 在修订稿 V2 写回应，教师从 V2 的回应追到 F1，再经 T1、S1 回到 V1。
