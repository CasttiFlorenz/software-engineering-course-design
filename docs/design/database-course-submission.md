# OD-02 课程、作业、答疑与提交数据模型

[Issue #104](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/104) · [SRS v1.0](../requirements/SRS.md) · [CL-01](../models/class-cl-01.puml) · [CL-02](../models/class-cl-02.puml)

作业要求、学生作品和作业答复各有独立的版本历史。读作业时取当前要求，互评时取截止封存的作品，读答复时先确定当前答复，再判断访问者是否有权查看这一版。

| 来源与用例 | 设计内容 | 走查重点 |
| --- | --- | --- |
| [R01](../user-stories/R01.md) · [UC-01](../requirements/SRS.md#uc-01)、[UC-02](../requirements/SRS.md#uc-02)、[UC-03](../requirements/SRS.md#uc-03) | [课程与作业要求](#requirements) | 更正后仍能查到原版及互评采用的维度 |
| [R02](../user-stories/R02.md) · [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06) | [交稿、封存与回执](#submissions) | [从一次提交查到当前稿、封存稿和回执](#receipt-example) |
| [R03-1](../user-stories/R03-1.md)、[R03-2](../user-stories/R03-2.md) · [UC-07](../requirements/SRS.md#uc-07)、[UC-08](../requirements/SRS.md#uc-08)、[UC-09](../requirements/SRS.md#uc-09) | [问题与答复](#qa) | [名单外学生使用直链时能否读到答复](#visibility-example) |

按 [PostgreSQL 17](technology-stack.md) 设计。三张 ER 分图下方分别列出对应的数据字典。名为 `id` 的列是该表的 `bigint` 主键，所有 `*_id` 同为 `bigint`。复合主键和共享主键单独标出。箭头表示外键，引用目标省略列名时指向 `id`。历史外键限制删除。字段默认非空，`?` 表示可空。时间戳均为 `timestamptz`，序号为从 1 开始的 `integer`。单行取值和字段组合由 `CHECK` 约束，涉及其他行的权限、数量和状态转换由事务核对。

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
| `course_members` 课程成员 | `id`、`course_id → courses`、`account_id`、`role text`、`active boolean`、`can_manage_assignments boolean` | `UNIQUE(course_id, account_id)`。账号标识取自认证系统。角色为 `student/teacher/ta`。只有教师可以获授作业管理权限。退课后停用成员，保留历史引用。 |
| `assignments` 作业 | `id`、`course_id → courses`、`allow_replacement boolean`、`draft_content jsonb?`、`current_requirement_version_id?` | 草稿内容与当前要求 ID 恰有一个非空。复合外键 `(id, current_requirement_version_id) → assignment_requirement_versions(assignment_id, id)` 保证当前要求属于本作业。 |
| `assignment_requirement_versions` 作业要求版本 | `id`、`assignment_id → assignments`、`version_no`、`title text`、`description text`、`deadline timestamptz`、`timezone text`、`max_size_bytes bigint`、`summary text?`、`published_by_member_id → course_members`、`published_at timestamptz` | `UNIQUE(assignment_id, version_no)`、`UNIQUE(assignment_id, id)`。标题、说明非空白，V1 可无摘要，更正须有非空白摘要。已发布版本的文件大小上限必填，`CHECK (max_size_bytes > 0)`。时区保留展示用名称，如 `Asia/Shanghai`。 |
| `requirement_formats` 允许格式 | `requirement_version_id → assignment_requirement_versions`、`extension text` | 主键 `(requirement_version_id, extension)`。扩展名去前导点、转小写，如 `pdf`、`txt`。 |
| `evaluation_criteria` 评价维度 | `id`、`requirement_version_id → assignment_requirement_versions`、`sort_no`、`name text`、`description text` | `UNIQUE(requirement_version_id, sort_no)`。维度名称与说明非空白。 |

草稿允许缺项，整份暂存标题、说明、格式、截止时间、时区及维度。发布后，格式与维度各自按要求版本拆表，避免多种格式与多个维度组合成重复行。维度有独立 ID，评语可直接引用。首发人和首发时间取 V1，最近更正人、时间与摘要取当前版。

1. **首次发布时**，锁定作业，核对发布者是本班有效教师且有作业管理权限。检查必填项、时区、至少一种格式、正整数的文件大小上限和一个带说明的维度，截止时刻须晚于服务器当前时间。同一事务写入 V1、格式及维度，再设置当前引用并清空草稿。失败回滚，学生仍看不到草稿。
2. **更正要求时**，锁定作业并比对 `baseVersion` 与当前版本号，合并变更后校验完整内容、摘要和作业阶段。追加完整快照并切换引用，版本冲突时要求重新核对。互评发布后禁止更改已引用的维度及说明，既有轮次仍引用发布时冻结的版本。更正不改写交稿或封存记录，截止后重开另行确认。
3. **学生查看要求时**，列表、详情和直链均核对成员资格、课程归属、发布状态和作业访问权。只读当前要求，截止后仍可查看。教师可按作业及版本号追溯历史。作业有当前要求即为 `published`，否则为 `draft`。是否进入互评由该作业的互评轮次发布时间判定。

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
| `submission_records` 提交记录 | `id`、`assignment_id → assignments`、`author_member_id → course_members`、`current_version_id?`、`sealed_version_id?` | `UNIQUE(assignment_id, author_member_id)`。两个指针分别与 `id` 组成复合外键，引用 `work_versions(submission_record_id, id)`。封存时当前稿必须存在且与封存稿相同。 |
| `work_versions` 作品版本 | `id`、`submission_record_id → submission_records`、`kind text`、`status text`、`version_no?`、`submitted_at timestamptz?`、`file_name text?`、`file_format text?`、`file_size bigint?`、`storage_key text?`、`request_key text?`、`request_hash text?` | `UNIQUE(submission_record_id, id)`、`UNIQUE(submission_record_id, version_no)`、`UNIQUE(submission_record_id, request_key)`。种类为交稿 `submission` 或修订 `revision`。文件按不可变存储键定位，大小以字节计且非负。 |
| `submission_receipts` 提交回执 | `id`、`work_version_id → work_versions` | `UNIQUE(work_version_id)`。每次成功首交或换稿在同一事务生成一张回执。修订不生成交稿回执。 |

**修订草稿**（`kind = revision`、`status = draft`）允许先保存反馈回应，此时版本号、提交时间、请求键及指纹均为空。文件名、格式、大小、存储键四项要么均为空，要么均有值。交稿和已确认的修订均为 `submitted`，必须具备全部文件字段、版本号、服务器保存时间、请求键及请求指纹。已提交的版本不可覆盖。提交记录的两个指针只允许选取本记录下已成功交稿且有回执的版本，种类、状态与回执的跨表检查由写入事务完成。

**写入顺序**（[ST-01](../models/st-01.puml)、[NFC-03](../requirements/SRS.md#nfc-03)）

1. 先提示学生检查署名，用独立存储键暂存上传文件，核实文件格式和实际大小。写入事务按作业、提交记录的顺序加锁。核对作业已发布、本人是本班有效学生且有作业访问权。首次提交按作业和作者唯一键取得或建立记录，换稿还需校验提交编号归属。
2. 在本记录内查找 `Idempotency-Key`。对操作、基准版本、文件名和文件内容摘要计算请求指纹。已成功且指纹相同则返回对应版本的原回执，即使已换稿或封存也不再写入。同键不同内容返回冲突。
3. 首交要求当前稿为空。换稿要求存在当前稿、允许替换且 `baseVersion` 与当前稿版本号相同。按锁内最新要求复核文件和截止时间。仅当文件已保存、尚未封存且服务器保存成功时间**严格早于**截止时刻，才在同一事务内写入交稿版本、回执并更新当前稿。首交记为 V1，换稿时递增版本号。使用实际保存时刻，不能以请求到达或事务开始时间代替。确认前取消、上传中断或事务失败不留下新版本和回执，未引用的暂存文件另行清理。
4. 封存与换稿按相同顺序加锁。到期后把每条有效提交的 `current_version_id` 写入空的 `sealed_version_id`，重复封存不改已选版本。没有有效提交就不封存。后续 [UC-21](../requirements/SRS.md#uc-21) 确认修订时沿用同一记录递增版本号，保留两个指针和原回执。

提交记录标识一名学生对一项作业的全部交稿。状态由指针推导，避免多处更新。无记录或当前稿为空时为未提交，无成功回执。有当前稿而未封存为 `submitted`，有封存稿为 `sealed`。回执编号取回执主键，提交编号取记录主键，文件名、版本号和时间取对应作品版本。作业名称由所属作业取得。

<a id="receipt-example"></a>

### 走查一　从提交记录核对版本

沿用 OD-04 的作业 101 和提交 501。作者先交 V1，再换为 V2，截止时封存 V2。作者确认 V3 修订后，仍应看到如下结果。

| 作品 ID | 版本与文件 | 回执 ID | 提交 501 中的引用 |
| --- | --- | --- | --- |
| 601 | V1 · `report.pdf` | 701 | 历史交稿 |
| 602 | V2 · `report-final.pdf` | 702 | 当前稿、封存稿 |
| 603 | V3 · `revision.pdf` | 无 | 修订扩展引用封存稿 602 |

服务先核对作业访问权。以下查询的 `$1` 是提交编号，`$2` 是登录会话对应的账号 ID。封存前用左连接保留已提交的记录。

```sql
SELECT s.id AS submission_id, s.assignment_id, c.version_no AS current_no,
       c.file_name, c.file_size, c.submitted_at, r.id AS receipt_id,
       f.version_no AS sealed_no,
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

作者查到 `current_no = 2`、`sealed_no = 2`、`receipt_id = 702` 和 V2 的保存时间，其他学生查不到这条记录。查历史交稿时沿 `work_versions.submission_record_id = 501` 筛选 `kind = 'submission'` 且已提交的版本，按作品 ID 关联各自回执，可找回 V1 与 701。若直接取最大版本号，会把修订 V3 误作互评初稿。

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

**提问或答复时**，服务核对作业已发布、成员有效且有作业访问权，锁定问答区后检查 `open` 为真，若设置了 `closes_at` 则还须早于该时刻。学生提交非空白问题后状态为 `pending`。教师或助教须有该作业的答疑授权才能处理。关闭问答停止写入，已有内容仍按权限读取。

**发布或更正答复时**，锁定问题，校验正文、统一答复标记与范围。范围为 `students` 时，服务端要求名单显式包含该问题的 `asker_member_id`，并逐人核对本班有效学生身份和作业访问权。缺少提问者或任一成员不符合条件时拒绝发布，保留原答复和名单。其他范围不写名单。

校验通过后，先将已有答复标为非当前，再写入新版及其名单。任一步失败全部回滚。当前答复存在时问题为 `answered`。首版时间对应 API 的 `publishedAt`，本版时间对应 `updatedAt`。按问题拆出历史版本，按答复版本拆出名单，避免更正时把旧名单授权带到新版。

**两次独立的可见性判断**（[SQ-02](../models/sq-02.puml)）

| 访问对象 | 学生可见条件（均须有本班作业访问权） | 展示范围 |
| --- | --- | --- |
| 原问题 | 提问者本人，或问题范围为 `class` | 同学看到实名或“匿名提问”，不返回账号、学号。提问者可查本人问题状态。 |
| 普通答复 | 当前有效且访问者为提问者 | 仅在原问题下展示，授权教学人员可处理。公开问题不会公开普通答复。 |
| 统一答复 | 当前有效，且范围为 `class` 或在该版 `students` 名单内 | 返回答复正文、更新时间、统一标记及可公开的问题摘要。隐藏提问者身份、实名或匿名设置和名单，不直接返回私有问题正文。 |

提问者从原问题进入时也要通过当前答复的名单校验。发布时检查提问者在名单内，读取时无需为提问者另设例外。

<a id="visibility-example"></a>

### 走查二　名单外学生访问指定答复

作业 101 的问题 301 有一条全班可见的答复 401。成员 21 提出的问题 302 已公开，原答复 400 全班可见。教师尝试将范围改为 `students`，只选成员 22。因为漏选提问者 21，系统拒绝更正，400 仍有效。教师改选 21 和 22 后发布成功，新版 402 生效。成员 23 在同班但不在名单内。

服务从会话确定账号，并核对目标作业访问权。列表与直链使用同一个查询。`$1` 是作业 ID，`$2` 是账号 ID，`$3` 是直链的答复 ID，列表传 `NULL`。从直链进入时按答复所属问题解析作业。

```sql
SELECT ans.id, ans.question_id, ans.content, ans.published_at AS updated_at, ans.unified
FROM assignment_answers ans
JOIN assignment_questions q ON q.id = ans.question_id
JOIN assignments a ON a.id = q.assignment_id
JOIN course_members m ON m.course_id = a.course_id AND m.account_id = $2
WHERE a.id = $1 AND a.current_requirement_version_id IS NOT NULL
  AND m.active AND m.role = 'student'
  AND ans.is_current_answer AND ans.unified
  AND ($3::bigint IS NULL OR ans.id = $3)
  AND (ans.scope = 'class' OR (ans.scope = 'students' AND EXISTS (
      SELECT 1 FROM answer_visibility_members v
      WHERE v.answer_id = ans.id AND v.member_id = m.id
  )));
```

| 访问者 | 统一答复列表 | 直链 402 | 旧直链 400 |
| --- | --- | --- | --- |
| 有效成员 21、22 | 401、402 | 返回 402 | 不返回正文 |
| 有效成员 23 | 仅 401 | 拒绝，无正文 | 不返回正文 |
| 外班学生、已停用成员、无作业访问权者 | 拒绝 | 拒绝，无正文 | 不返回正文 |

同一问题的新版不可见时，不能回退到旧版。直链查不到授权行时不返回正文或问题摘要，列表没有可见行时返回空列表。

## 4. 与互评模型及 API 的对应关系

[OD-03 总 ER 图草稿](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) 合图时沿用下列键。所有跨模块引用使用 ID，版本号只在所属作业、提交记录或问题内唯一。

| OD-02 提供的键 | OD-03 使用方式 |
| --- | --- |
| `course_members.id`、`course_members.course_id`、`assignments.id`、`assignments.course_id` | `review_rounds.assignment_id` 引用作业。评阅人、作者、讨论者、补派人及核查人均引用课程成员 ID。写入事务核对同一课程、角色和相应权限，不能用账号 ID 代替成员 ID。 |
| `assignment_requirement_versions.id`、`assignment_id` 和 `evaluation_criteria.id`、`requirement_version_id` | `review_rounds.requirement_version_id` 固定本作业的一版要求。`review_feedback.criterion_id` 对应的维度必须属于该版。 |
| `submission_records.id`、`assignment_id`、`author_member_id`、`sealed_version_id` 和 `work_versions.id`、`submission_record_id` | `review_slots.sealed_version_id` 引用该作业已封存的作品 ID。沿作品回到提交记录，校验封存指针并排除作者自评。 |
| `work_versions.id`、`version_no`、`kind`、`status` | `revision_versions.work_version_id` 扩展修订版本，`base_sealed_version_id` 指向同一提交记录的封存稿。示例为 `(603, 602)`。修订草稿有 ID，确认时才分配版本号。 |

相对总图草稿，本分图增加 `requirement_formats` 和 `assignment_qa_staff`，补齐要求发布人和当前要求的引用。当前答复由 `assignment_answers.is_current_answer` 的部分唯一索引选出，合图时无需再画从问题指向答复的第二条外键。

[OD-04 接口草稿](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/110) 中 ID 用 `int64`，版本号用 `int32`，时间按 UTC 输出。以下字段可直接供接口实现核对。

| 接口字段 | 数据来源 |
| --- | --- |
| `currentRequirementVersionId`、`currentVersionNo`、`criteria[].id` | 当前要求 ID、该版 `version_no`、按 `sort_no` 排列的维度 ID。草稿无当前 ID，版本号展示为 0。 |
| `format.allowedExtensions`、`format.maxSizeBytes` | 对应版本的 `requirement_formats.extension` 列表及 `max_size_bytes`（字节）。按 OD-04 的 `FileFormat` 契约，提供格式时须包含大小上限。更正未传 `format` 时沿用原版配置。上传文件大小等于上限时允许，超过时拒绝。 |
| `submissionId`、`versionNo`、`sealedVersionNo`、`isCurrent` | 提交记录 ID、交稿版本号、封存指针所指版本号、作品 ID 是否等于当前稿 ID。未封存时 `sealedVersionNo` 为空。 |
| `fileName`、`fileSize`、`submittedAt` | `work_versions.file_name`、`file_size`（`bigint`，字节）、`submitted_at`。存储键仅供服务定位文件。匿名评阅不返回原始文件名。 |
| `isCurrent`（答复）、`visibility.scope`、`visibility.memberIds` | `assignment_answers.is_current_answer`、该版 `scope` 及其名单内的 `member_id`。名单用于授权配置与校验，学生读取答复时省略。 |
