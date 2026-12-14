# OD-02 课程、作业、答疑与提交数据模型

[Issue #104](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/104) · [SRS v1.0](../requirements/SRS.md) · [CL-01](../models/class-cl-01.puml) · [CL-02](../models/class-cl-02.puml)

| 来源与用例 | 设计内容 | 走查重点 |
| --- | --- | --- |
| [R01](../user-stories/R01.md) · [UC-01](../requirements/SRS.md#uc-01)、[UC-02](../requirements/SRS.md#uc-02)、[UC-03](../requirements/SRS.md#uc-03) | [课程与作业要求](#requirements) | 更正后仍能查到原版及互评采用的维度 |
| [R02](../user-stories/R02.md) · [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06) | [交稿、封存与回执](#submissions) | [查当前稿、封存稿和回执](#receipt-example) |
| [R03-1](../user-stories/R03-1.md)、[R03-2](../user-stories/R03-2.md) · [UC-07](../requirements/SRS.md#uc-07)、[UC-08](../requirements/SRS.md#uc-08)、[UC-09](../requirements/SRS.md#uc-09) | [问题与答复](#qa) | [核对名单外学生的直链权限](#visibility-example) |

[PostgreSQL 17](technology-stack.md) 数据字典中，`id` 是本表主键，所有 ID 均为 `bigint`，版本号、排序号为从 1 开始的 `integer`。复合主键和共享主键另列。`→` 表示外键，省略目标列时引用 `id`。历史记录限制删除。`?` 表示可空，其他字段非空。数据库检查主外键、唯一性和行内取值，事务核对跨表归属、权限和状态变更。

<a id="requirements"></a>

## 1. 课程与作业要求

```mermaid
erDiagram
    courses ||--o{ course_members : "成员"
    courses ||--o{ assignments : "开设"
    assignments ||--o{ assignment_requirement_versions : "要求历史"
    assignments o|--o| assignment_requirement_versions : "当前要求"
    course_members ||--o{ assignment_requirement_versions : "发布或更正"
    assignment_requirement_versions ||--|{ requirement_formats : "允许格式"
    assignment_requirement_versions ||--|{ evaluation_criteria : "维度快照"
```

| 表 | 字段与引用 | 键与约束 |
| --- | --- | --- |
| `courses` 课程 | `id`、`code text`、`name text` | `UNIQUE(code)`。课程编号标识一个教学班。 |
| `course_members` 课程成员 | `id`、`course_id → courses`、`account_id`、`role text`、`active boolean`、`can_manage_assignments boolean` | `UNIQUE(course_id, account_id)`。账号来自认证系统，角色为 `student/teacher/ta`。退课停用成员，保留历史引用。 |
| `assignments` 作业 | `id`、`course_id → courses`、`allow_replacement boolean`、`draft_content jsonb?`、`current_requirement_version_id?` | 草稿内容与当前要求 ID 恰有一个非空。复合外键 `(id, current_requirement_version_id) → assignment_requirement_versions(assignment_id, id)` 保证当前要求属于本作业。 |
| `assignment_requirement_versions` 作业要求版本 | `id`、`assignment_id → assignments`、`version_no`、`title text`、`description text`、`deadline timestamptz`、`timezone text`、`max_size_bytes bigint`、`summary text?`、`published_by_member_id → course_members`、`published_at timestamptz` | `UNIQUE(assignment_id, version_no)`、`UNIQUE(assignment_id, id)`。标题、说明非空白，V1 可无摘要，更正须有非空白摘要。已发布版本的文件大小上限必填，`CHECK (max_size_bytes > 0)`。时区保留展示用名称，如 `Asia/Shanghai`。 |
| `requirement_formats` 允许格式 | `requirement_version_id → assignment_requirement_versions`、`extension text` | 主键 `(requirement_version_id, extension)`。扩展名去前导点、转小写，如 `pdf`、`txt`。 |
| `evaluation_criteria` 评价维度 | `id`、`requirement_version_id → assignment_requirement_versions`、`sort_no`、`name text`、`description text` | `UNIQUE(requirement_version_id, sort_no)`。维度名称与说明非空白。 |

草稿按 OD-04 的 `AssignmentDraftInput` 整体保存。教师须有本课程作业管理权限。首发时检查必填内容、时区、正整数的文件大小上限、至少一种格式和一个带说明的维度，截止时间须晚于服务器当前时间。首发成功后写入要求 V1 并清空草稿。格式和维度分别按版本保存，避免每种格式都重复一组维度。

更正时核对 `baseVersion` 和作业阶段，未传 `format` 时沿用原配置。追加完整快照并切换当前要求。校验或保存失败则保留原草稿或原版。首发人和时间取 V1，更新时间、摘要取当前版。本班有访问权的学生只能读取已发布作业的当前要求，截止后仍可查看。互评已引用的维度及说明禁止更改，更正不改写提交或封存记录。

例如作业 101 将截止日从 12 月 15 日延到 20 日。V1 的要求 ID 为 9001，维度 ID 为 7001。V2 的要求 ID 为 9002，相同内容的维度也有新 ID 7002，因为每条维度只属于一版要求。

<a id="submissions"></a>

## 2. 交稿、封存与回执

```mermaid
erDiagram
    assignments ||--o{ submission_records : "收取"
    course_members ||--o{ submission_records : "作者"
    submission_records ||--o{ work_versions : "作品历史"
    work_versions o|--o| submission_records : "当前稿"
    work_versions o|--o| submission_records : "封存稿"
    work_versions ||--o| submission_receipts : "成功交稿"
```

| 表 | 字段与引用 | 键与约束 |
| --- | --- | --- |
| `submission_records` 提交记录 | `id`、`assignment_id → assignments`、`author_member_id → course_members`、`current_version_id?`、`sealed_version_id?` | `UNIQUE(assignment_id, author_member_id)`。两个指针分别与 `id` 组成复合外键，引用 `work_versions(submission_record_id, id)`。指针只能引用有回执的交稿，封存后两者须指向同一版。 |
| `work_versions` 作品版本 | `id`、`submission_record_id → submission_records`、`status text`、`version_no?`、`submitted_at timestamptz?`、`file_name text?`、`file_format text?`、`file_size bigint?`、`storage_key text?`、`request_key text?` | `UNIQUE(submission_record_id, id)`、`UNIQUE(submission_record_id, version_no)`、`UNIQUE(submission_record_id, request_key)`。大小以字节计且非负。 |
| `submission_receipts` 提交回执 | `id`、`work_version_id → work_versions` | `UNIQUE(work_version_id)`。每次成功首交或换稿在同一事务生成一张回执。修订不生成交稿回执。 |

提交记录关联作业与作者，作品版本记录文件及保存时间。交稿关联回执，修订关联 OD-03 的 `revision_versions`，二者互斥。只有修订草稿可为 `draft`，确认前无正式版本号和提交时间。已提交版本为 `submitted`，文件信息、版本号和提交时间完整，内容不可覆盖。交稿遵循 [ST-01](../models/st-01.puml) 和 [NFC-03](../requirements/SRS.md#nfc-03)。

- **首交与换稿**均核对本班学生身份、作业访问权、提交归属、格式和大小。文件大小等于上限时允许，超过时拒绝。首交须无有效稿。换稿须允许替换，且 `baseVersion` 与当前稿一致。仅在尚未封存且服务器保存成功时间严格早于截止时，才一并保存新版本、回执和当前稿引用。失败保留原状。
- **重复请求**按提交记录内的 `request_key` 识别。首交和换稿均须提供 `Idempotency-Key`，相同请求返回原回执，同键不同内容拒绝。
- **截止时**将提交记录的 `current_version_id` 复制到 `sealed_version_id`，固定最后一份有效交稿。未提交则无回执、无封存稿。后续修订沿用提交记录递增版本号，两个指针和交稿回执保持不变。

<a id="receipt-example"></a>

**走查一　核对交稿回执**　作业 101 的提交 501 先交 V1，换为 V2，封存后再交修订 V3。服务先核对作业访问权，传入提交编号 `$1` 和会话账号 `$2`，查询本人的交稿回执。

```sql
SELECT s.id AS submission_id, s.assignment_id, c.version_no AS current_no,
       c.file_name, c.file_size, c.submitted_at, r.id AS receipt_id, f.version_no AS sealed_no,
       CASE WHEN f.id IS NULL THEN 'submitted' ELSE 'sealed' END AS status
FROM submission_records s
JOIN assignments a ON a.id = s.assignment_id
JOIN course_members m ON m.id = s.author_member_id AND m.course_id = a.course_id
JOIN work_versions c ON c.id = s.current_version_id
JOIN submission_receipts r ON r.work_version_id = c.id
LEFT JOIN work_versions f ON f.id = s.sealed_version_id
WHERE s.id = $1 AND m.account_id = $2 AND m.active AND m.role = 'student'
  AND a.current_requirement_version_id IS NOT NULL;
```

| 版本 | 作品 ID | 回执 ID | 封存后如何查找 |
| --- | --- | --- | --- |
| V1 · `report.pdf` | 601 | 701 | 按 `submission_record_id = 501` 查询历史版本，按作品 ID 关联回执。 |
| V2 · `report-final.pdf` | 602 | 702 | 查询返回 `current_no = 2`、`sealed_no = 2`、`receipt_id = 702`。封存前 `sealed_no` 为空。 |
| V3 · `revision.pdf` | 603 | 无 | 修订扩展以 602 为封存初稿。按最大版本号选稿会误取 V3。 |

<a id="qa"></a>

## 3. 问题与答复

```mermaid
erDiagram
    assignments ||--o| assignment_qa_spaces : "答疑区"
    assignment_qa_spaces ||--o{ assignment_qa_staff : "授权"
    course_members ||--o{ assignment_qa_staff : "答疑人员"
    assignment_qa_spaces ||--o{ assignment_questions : "收录"
    course_members ||--o{ assignment_questions : "提问"
    assignment_questions ||--o{ assignment_answers : "答复历史"
    course_members ||--o{ assignment_answers : "发布"
    assignment_answers ||--o{ answer_visibility_members : "指定名单"
    course_members ||--o{ answer_visibility_members : "获准学生"
```

| 表 | 字段与引用 | 键与约束 |
| --- | --- | --- |
| `assignment_qa_spaces` 问答区 | `assignment_id → assignments`、`open boolean`、`closes_at timestamptz?` | 主键 `assignment_id`。每项作业至多一个问答区，未设置关闭时间时按开关控制。 |
| `assignment_qa_staff` 答疑授权 | `assignment_id → assignment_qa_spaces.assignment_id`、`member_id → course_members` | 主键 `(assignment_id, member_id)`。每行授予本班教师或助教对这一项作业的答疑权，撤销授权不删除历史答复。 |
| `assignment_questions` 问题 | `id`、`assignment_id → assignment_qa_spaces.assignment_id`、`asker_member_id → course_members`、`content text`、`identity_mode text`、`scope text`、`asked_at timestamptz` | 正文非空白。身份为 `real/anonymous`。默认范围 `asker_teachers`，获准公开后为 `class`。 |
| `assignment_answers` 答复版本 | `id`、`question_id → assignment_questions`、`version_no`、`published_by_member_id → course_members`、`content text`、`unified boolean`、`scope text`、`is_current_answer boolean`、`published_at timestamptz` | `UNIQUE(question_id, version_no)`。正文非空白。普通答复只取 `asker_teachers`，统一答复只取 `class/students`。在 `is_current_answer` 为真时对 `question_id` 建部分唯一索引。 |
| `answer_visibility_members` 指定学生 | `answer_id → assignment_answers`、`member_id → course_members` | 主键 `(answer_id, member_id)`。名单属于一版答复，每名学生在该版最多出现一次。 |

本班有作业访问权的学生可在已发布作业下提问。写入时须确认问答区开放、正文非空白。若设置了关闭时间，还须在该时间之前。教师或助教须有该作业的答疑授权。问答关闭后仍可按权限读取。

发布或更正指定答复（`students`）时，名单须显式包含提问者 `asker_member_id`，每人都须是有作业访问权的本班有效学生。任一条件不满足时拒绝发布，保留原答复和名单。其他范围不写名单。

旧版失效、新版和本版名单一起提交，失败时回滚。问题有当前答复时为 `answered`，否则为 `pending`。答复的首版和当前版发布时间分别对应 `publishedAt` 和 `updatedAt`。按 [SQ-02](../models/sq-02.puml) 分开判断原问题和答复的可见性。原问题公开不会扩大答复范围，答复更正也不沿用旧版授权。

| 对象 | 学生读取条件及展示 |
| --- | --- |
| 原问题 | 本人可查看问题和状态。其他同学只见本班公开的问题，按设置显示姓名或“匿名提问”。 |
| 普通答复 | 仅提问者可在原问题下查看当前答复。授权教学人员可处理。 |
| 统一答复 | 原问题入口、列表和直链都需核对作业访问权。指定范围还须在本版名单内。展示对应问题的可公开摘要、当前答复、更新时间和统一标记，隐藏提问者身份、身份设置和名单。 |

<a id="visibility-example"></a>

**走查二　核对名单外学生的权限**　作业 101 的答复 401 全班可见。成员 21 提出公开问题 302，原答复 400 全班可见。教师更正时只选 22，因漏选提问者 21 被拒绝，400 仍有效。改选 21、22 后新版 402 生效。

服务核对作业访问权后，按作业 ID `$1`、会话账号 `$2` 和答复 ID `$3` 查询。列表传 `NULL`，直链传目标 ID。

```sql
SELECT ans.id, ans.question_id, ans.content, ans.published_at AS updated_at, ans.unified
FROM assignment_answers ans
JOIN assignment_questions q ON q.id = ans.question_id
JOIN assignments a ON a.id = q.assignment_id
JOIN course_members m ON m.course_id = a.course_id AND m.account_id = $2
WHERE a.id = $1 AND a.current_requirement_version_id IS NOT NULL
  AND m.active AND m.role = 'student' AND ans.is_current_answer AND ans.unified
  AND ($3::bigint IS NULL OR ans.id = $3)
  AND (ans.scope = 'class' OR (ans.scope = 'students' AND EXISTS (
      SELECT 1 FROM answer_visibility_members v
      WHERE v.answer_id = ans.id AND v.member_id = m.id
  )));
```

提问者与其他学生执行相同的名单校验。成员 21、22 可读 401 和 402。同班成员 23 只能读 401，直链 402 不返回正文。任何学生都不能通过旧链接 400 读取历史答复。无可见项时列表为空，跨班或已停用的成员无权访问。

## 4. 跨模块引用

| 使用方 | 共享标识与关联 |
| --- | --- |
| OD-03 互评轮次与人员 | `review_rounds.assignment_id → assignments.id`。作者、评阅人和操作人引用 `course_members.id`，核对成员与作业的 `course_id` 一致。 |
| OD-03 评阅维度 | `review_rounds.requirement_version_id → assignment_requirement_versions.id`，要求属于本作业。`review_feedback.criterion_id → evaluation_criteria.id`，维度的 `requirement_version_id` 须与轮次冻结的要求一致。 |
| OD-03 封存与修订 | `review_slots.sealed_version_id → work_versions.id`，经 `submission_record_id` 校验对应作业、作者和封存指针。`revision_versions.work_version_id` 和 `base_sealed_version_id` 分别引用同一提交记录的修订稿和封存稿。 |
| OD-04 作业与文件 | ID 为 `int64`，版本号为 `int32`。时间按 UTC 输出，另保留展示时区。`allowedExtensions` 取自 `requirement_formats`，`maxSizeBytes` 对应 `max_size_bytes`（字节）。`fileName`、`fileSize`、`submittedAt` 分别取自 `work_versions` 的 `file_name`、`file_size`、`submitted_at`。 |
| OD-04 当前版本 | `currentRequirementVersionId` 指向当前要求，草稿时为空且展示版本号 0。作品的 `isCurrent` 由当前稿指针判定，答复的 `isCurrent` 直接取 `is_current_answer`。 |
