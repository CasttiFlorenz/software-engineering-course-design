# 研改 - 账号、课程、作业、答疑与提交数据模型

> 设计过程材料，随概要设计维护，不单独定稿。

[Issue #104](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/104) - [SRS v1.1](../../02-requirements/SRS.md) - [CL-01](../../03-analysis/models/classes/class-cl-01.puml) - [CL-02](../../03-analysis/models/classes/class-cl-02.puml) - [PostgreSQL 17](../architecture/technology-stack.md)

| 模块 | 调研 | 用例 | 验收示例 |
| --- | --- | --- | --- |
| [课程与作业要求](#requirements) | [R01](../../01-research/stories/sources/R01.md) | [UC-01](../../02-requirements/SRS.md#uc-01)、[UC-02](../../02-requirements/SRS.md#uc-02)、[UC-03](../../02-requirements/SRS.md#uc-03) | [追溯延期前的要求](#requirement-example) |
| [交稿、封存与回执](#submissions) | [R02](../../01-research/stories/sources/R02.md) | [UC-04](../../02-requirements/SRS.md#uc-04)、[UC-05](../../02-requirements/SRS.md#uc-05)、[UC-06](../../02-requirements/SRS.md#uc-06) | [查当前稿、封存稿和回执](#receipt-example) |
| [问题与答复](#qa) | [R03-1](../../01-research/stories/sources/R03-1.md)、[R03-2](../../01-research/stories/sources/R03-2.md) | [UC-07](../../02-requirements/SRS.md#uc-07)、[UC-08](../../02-requirements/SRS.md#uc-08)、[UC-09](../../02-requirements/SRS.md#uc-09) | [检查名单外学生的权限](#visibility-example) |
| [账号与课程成员](#identity) | [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142)、[#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) | [UC-24 至 UC-29](../../02-requirements/SRS.md#uc-24) | [核对激活、改密、换绑与恢复](../../05-detailed-design/test-plan.md#m1-identity) |

**图例**　`PK` 主键，`FK` 外键，`UQ` 唯一约束，`UIX` 唯一索引。只有标注 `?` 的字段可空。连线旁标外键字段，复合外键用括号标出。两端数字表示关联条数，`*` 表示不限。

**字段约定**　所有 ID 均为 `bigint`。版本号和排序号用 `integer`，从 1 开始。`id` 为本表主键，`→` 默认引用目标表的 `id`。数据库限制删除历史记录，事务负责校验归属、权限和状态。

<a id="requirements"></a>

## 1. 课程与作业要求

**每次更正都生成新版本。** 文件格式和评价维度分别按版本保存，同一版的多种格式共用一组维度。

![图 1 课程与作业要求 ER 图](er-course-requirements.png)

[图 1 - draw.io 源文件](er-course-requirements.drawio)

<details>
<summary>数据字典（6 张表）</summary>

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `courses` 课程 | `id`、`code text`、`name text` | `UNIQUE(code)`，每个编号对应一个教学班。 |
| `course_members` 课程成员 | `id`、`course_id → courses`、`account_id → accounts`、`role text`、`active boolean`、`can_manage_assignments boolean` | `UNIQUE(course_id, account_id)`。账号见[账号数据字典](#identity)，角色为 `student`、`teacher` 或 `ta`。退课时停用成员，保留历史引用。 |
| `assignments` 作业 | `id`、`course_id → courses`、`allow_replacement boolean`、`draft_content jsonb?`、`current_requirement_version_id?` | 草稿与当前要求恰有一项非空。复合外键 `(id, current_requirement_version_id) → assignment_requirement_versions(assignment_id, id)`。 |
| `assignment_requirement_versions` 作业要求版本 | `id`、`assignment_id → assignments`、`version_no`、`title text`、`description text`、`deadline timestamptz`、`timezone text`、`max_size_bytes bigint`、`summary text?`、`published_by_member_id → course_members`、`published_at timestamptz` | `UNIQUE(assignment_id, version_no)`、`UNIQUE(assignment_id, id)`、`CHECK (max_size_bytes > 0)`。标题、说明和更正摘要不得为空白，首版可无摘要。 |
| `requirement_formats` 允许格式 | `requirement_version_id → assignment_requirement_versions`、`extension text` | 主键 `(requirement_version_id, extension)`。扩展名去掉前导点并转为小写。 |
| `evaluation_criteria` 评价维度 | `id`、`requirement_version_id → assignment_requirement_versions`、`sort_no`、`name text`、`description text` | `UNIQUE(requirement_version_id, sort_no)`。名称和说明均不得为空白。 |

</details>

- **首次发布**　教师须有作业管理权限。作业须设置时区、文件大小上限、至少一种格式和一个评价维度。截止时间须晚于服务器当前时间。发布成功后清空草稿，V1 生效。
- **更正**　核对作业阶段和 `baseVersion`。未传 `format` 时沿用原配置。新版生效后，旧版、已用于互评的维度和交稿记录保持不变。发布或更正失败时保留原状。
- **查看**　本班有访问权的学生只能查看当前已发布版本，截止后仍可查阅。

<a id="requirement-example"></a>

### 验收示例一　作业延期

作业 101 从 12 月 15 日延期至 20 日。即使评价维度内容未变，新版要求 9002 也使用新维度 7002。原要求 9001 仍关联维度 7001。

<a id="submissions"></a>

## 2. 交稿、封存与回执

**截止时封存最后一份有效稿。** 同一学生在同一作业下的所有版本共用一条提交记录。

![图 2 交稿、封存与回执 ER 图](er-submission-receipts.png)

[图 2 - draw.io 源文件](er-submission-receipts.drawio) - [状态图 ST-01](../../03-analysis/models/state/st-01.puml) - [一致性要求 NFC-03](../../02-requirements/SRS.md#nfc-03)

<details>
<summary>数据字典（3 张表）</summary>

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `submission_records` 提交记录 | `id`、`assignment_id → assignments`、`author_member_id → course_members`、`current_version_id?`、`sealed_version_id?` | `UNIQUE(assignment_id, author_member_id)`。当前稿、封存稿各自与 `id` 组成复合外键，引用 `work_versions(submission_record_id, id)`。 |
| `work_versions` 作品版本 | `id`、`submission_record_id → submission_records`、`status text`、`version_no?`、`submitted_at timestamptz?`、`file_name text?`、`file_format text?`、`file_size bigint?`、`storage_key text?`、`request_key text?` | `UNIQUE(submission_record_id, id)`、`UNIQUE(submission_record_id, version_no)`、`UNIQUE(submission_record_id, request_key)`。文件大小以字节计，须非负。 |
| `submission_receipts` 提交回执 | `id`、`work_version_id → work_versions` | `UNIQUE(work_version_id)`。每份有效交稿对应一张回执，修订稿无交稿回执。 |

`draft` 仅用于修订草稿，无正式版本号和提交时间。`submitted` 必须有完整的文件信息、版本号和提交时间，内容不可覆盖。

</details>

交稿时核对本班学生身份、作业访问权、作品归属和文件格式。文件大小不得超过上限。

- **首交与换稿**　无有效稿时可首交。换稿仅限允许替换的作业，且 `baseVersion` 必须与当前稿一致。
- **保存**　封存后拒绝交稿。服务器保存成功时间须早于截止时间。新版本、回执和当前稿引用一起写入，失败则全部回滚。
- **重试**　首交和换稿均须提供 `Idempotency-Key`。同一提交记录内，同键同内容返回原回执，同键不同内容则拒绝。
- **封存**　截止时将 `current_version_id` 复制到 `sealed_version_id`。未交稿时两者均为空。后续修订按序追加版本，原回执、当前稿和封存稿保持不变。

<a id="receipt-example"></a>

### 验收示例二　换稿后再修订

作业 101 的提交记录 501 在截止前从 V1 换到 V2，封存后又提交修订稿 V3。

| 版本 | 作品 ID | 回执 ID | 封存后 |
| --- | --- | --- | --- |
| V1 | 601 | 701 | 历史稿，可按作品 ID 查回执 |
| **V2** | **602** | **702** | **当前稿和封存稿** |
| V3 | 603 | 无 | 修订稿，以 602 为初稿 |

<details>
<summary>查看 SQL - 查询本人的当前稿、封存稿和回执</summary>

校验作业访问权后，传入提交编号 `$1` 和会话账号 `$2`。封存前 `sealed_no` 为空，封存后本例返回 `current_no = 2`、`sealed_no = 2`、`receipt_id = 702`。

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

</details>

<a id="qa"></a>

## 3. 问题与答复

**公开问题不会扩大答复范围。** 从原问题、列表或直链查看答复，都要核对作业访问权和当前答复的可见范围。

![图 3 问题与答复 ER 图](er-qa-visibility.png)

[图 3 - draw.io 源文件](er-qa-visibility.drawio) - [答疑流程 SQ-02](../../03-analysis/models/sequence/sq-02.puml)

<details>
<summary>数据字典（5 张表）</summary>

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `assignment_qa_spaces` 问答区 | `assignment_id → assignments`、`open boolean`、`closes_at timestamptz?` | 主键 `assignment_id`。每项作业至多一个问答区。开放时仅在关闭时间之前可写，未设时间则按开关控制。 |
| `assignment_qa_staff` 答疑授权 | `assignment_id → assignment_qa_spaces.assignment_id`、`member_id → course_members` | 主键 `(assignment_id, member_id)`。撤销授权时保留历史答复。 |
| `assignment_questions` 问题 | `id`、`assignment_id → assignment_qa_spaces.assignment_id`、`asker_member_id → course_members`、`content text`、`identity_mode text`、`scope text`、`asked_at timestamptz` | 正文不得为空白。身份为 `real` 或 `anonymous`。可见范围默认为 `asker_teachers`，获准公开后为 `class`。 |
| `assignment_answers` 答复版本 | `id`、`question_id → assignment_questions`、`version_no`、`published_by_member_id → course_members`、`content text`、`unified boolean`、`scope text`、`is_current_answer boolean`、`published_at timestamptz` | `UNIQUE(question_id, version_no)`。正文不得为空白。对 `is_current_answer` 为真的行按 `question_id` 建唯一索引。 |
| `answer_visibility_members` 指定学生 | `answer_id → assignment_answers`、`member_id → course_members` | 主键 `(answer_id, member_id)`。名单随答复版本保存。 |

</details>

作业发布后，本班有访问权的学生可在问答区开放期间提问。仅获授权的教师或助教可答复。关闭后仍可按权限查阅。

| 对象 | 学生可见范围 |
| --- | --- |
| 原问题 | 提问者可查看正文和状态。其他同学只看本班公开问题，按设置显示姓名或“匿名提问”。 |
| 普通答复 `asker_teachers` | 仅提问者可在原问题下查看当前答复。 |
| 统一答复 `class` / `students` | 全班或本版名单内的学生可查看公开摘要、当前答复、更新时间及统一标记。隐藏提问者身份、身份设置和名单。 |

仅指定答复（`students`）保存名单。名单必须包含提问者，每名学生都须是本班有效成员且有作业访问权。更正时在同一事务中切换答复版本和名单，失败则保留原版。

<a id="visibility-example"></a>

### 验收示例三　缩小答复范围

学生 21 在作业 101 下提出公开问题 302。教师将答复 400 从全班可见改为指定可见，另一条答复 401 仍对全班开放。

| 操作 | 预期结果 |
| --- | --- |
| 只选 22 | 缺少提问者 21，更正失败，400 仍有效。 |
| 选择 21、22 | 新版 402 生效。21、22 可读 401 和 402，旧链接 400 对所有学生失效。 |
| 名单外的学生 23 打开列表或直链 | 列表只显示 401，直链 402 不返回正文。 |

<details>
<summary>查看 SQL - 查询学生可见的统一答复</summary>

`$1` 为作业 ID，`$2` 为会话账号。列表查询将 `$3` 设为 `NULL`，直链查询传入答复 ID。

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

</details>

## 4. 跨模块引用

### OD-03 互评与修订

| 引用 | 一致性要求 |
| --- | --- |
| `review_rounds.assignment_id → assignments.id` | 作者、评阅人和操作人均引用 `course_members.id`，且与作业同属一门课程。 |
| `review_rounds.requirement_version_id → assignment_requirement_versions.id` | 轮次冻结的要求版本必须属于本作业。 |
| `review_feedback.criterion_id → evaluation_criteria.id` | 维度必须属于轮次冻结的要求版本。 |
| `review_slots.sealed_version_id → work_versions.id` | 通过提交记录核对作业、作者和封存稿。 |
| `revision_versions.work_version_id`、`base_sealed_version_id` | 分别引用同一提交记录的修订稿和封存稿。修订稿与交稿回执互斥。 |

<details>
<summary>OD-04 接口字段映射</summary>

ID 用 `int64`，版本号用 `int32`。时间按 UTC 输出，另保留展示时区。

| 对象 | 映射 |
| --- | --- |
| 作业 | 草稿按 `AssignmentDraftInput` 保存，`currentRequirementVersionId` 为空，展示版本号 0。首发人和时间取 V1，更新时间与摘要取当前版。 |
| 文件 | `allowedExtensions` 取自 `requirement_formats`，`maxSizeBytes` 对应 `max_size_bytes`。`fileName`、`fileSize`、`submittedAt` 取自 `work_versions` 的 `file_name`、`file_size`、`submitted_at`。 |
| 版本 | 作品的 `isCurrent` 由当前稿引用判定，答复的 `isCurrent` 取 `is_current_answer`。 |
| 答疑 | 有当前答复时问题为 `answered`，否则为 `pending`。`publishedAt` 和 `updatedAt` 分别取首版和当前版答复的发布时间。 |

</details>

<a id="identity"></a>

## 5. 账号、会话与邮箱验证

![账号与课程成员的关系](er-identity.png)

[可编辑 ER 图](er-identity.drawio) | [账号接口](../api/identity.yaml) | [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142) | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)

同一登录名可对应多门课程的成员关系。角色及有效状态按课程分别保存，移除成员只停用本课关系。账号的登录凭据、会话和邮箱验证请求通过账号主键关联。详见[概要设计 §3.8 的字段、约束与迁移规则](../high-level-design.md#identity)。
