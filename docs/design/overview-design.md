# 研改概要设计规约

评审稿 | 第 6 课 | [汇总任务 #108](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/108)

[1 范围与依据](#section-1) | [2 系统架构](#section-2) | [3 数据库设计](#section-3) | [4 接口设计](#section-4) | [5 跨模块设计核对表](#section-5) | [6 评审记录](#section-6)

<a id="section-1"></a>

## 1. 范围与依据

覆盖一个班级从教师发布作业、学生交稿到互评、补派和修订验收的完整过程。设计依据为 [SRS](../requirements/SRS.md)、[需求分析规约](../requirements/analysis-model-report.md)和[模型追溯矩阵](../requirements/analysis-model-traceability.md)。

<a id="section-2"></a>

## 2. 系统架构

四张图依次说明谁能访问系统、业务状态由谁维护、构件如何协作，以及一次请求如何落到服务和数据库。点击图注可打开可编辑图源。

<a id="fig-1"></a>

### 2.1 系统边界

![研改体系结构语境图](system-context.png)

[图 1　系统与外部参与者之间的数据交换](system-context.drawio)

按交互场景拆分学生身份。同一账号交稿时取得本人的回执，评阅时只能打开分配给自己的匿名封存稿，作为作者时可以针对收到的评语发起追问。授权取决于当前课程、作业和具体资源的关系。教师管理作业并验收修订，助教依作业授权执行答疑、调整人数或补派等操作。查询真实身份需要单独授权并保留查询记录。

邮件服务只接收收件地址、登录入口与评阅期限，返回投递结果。收件人登录后由系统重新核验任务归属。图中「维度评分」的数值范围及必填性尚未在 [UC-14](../requirements/SRS.md#uc-14) 中约定，当前接口设计以评价维度、意见正文和定位范围为准。

相关决策见 [ADR-001](adr/001-application-architecture.md#adr-001)。

<a id="fig-2"></a>

### 2.2 业务构件

![研改业务架构图](business-modules.png)

[图 2　六个业务领域及其共享能力](business-modules.drawio)

从左到右的业务关系可沿一次交稿追踪。作业规则规定期限和评价维度，交稿构件锁定有效版本，评阅分配据此生成席位及任务。后续补派改变承担席位的任务，修订产生独立版本。二者都必须保留原有记录，便于教师核对过程。

| 领域 | 负责维护的业务事实 | 向其他构件提供的依据 |
| --- | --- | --- |
| 作业与答疑 | 已发布要求、期限、评价维度、问题及答复范围 | 当前规则和可见答复 |
| 交稿与封存 | 提交记录、作品版本、回执及封存关系 | 截止时的有效版本与封存清单 |
| 互评组织 | 评阅量、轮次、席位及任务归属 | 本人任务和各席位的有效结果 |
| 匿名评阅与讨论 | 评阅意见、初稿位置、讨论消息 | 可见评语、讨论参与关系及原文位置 |
| 漏评与补派 | 缺额处置、补派记录、迟交处置和提醒待办 | 补派历史及投递状态 |
| 修订与验收 | 修订版本、反馈回应和修改位置 | 所选版本的反馈落实情况与对照结果 |

课程授权、身份审计、数据访问、文件访问和邮件接口供多个领域复用。业务构件决定允许执行的动作，公共能力负责执行相应检查和读写。例如补派构件发起替换，席位当前指向哪项任务仍由评阅任务管理统一维护。

相关决策见 [ADR-002](adr/001-application-architecture.md#adr-002)。

<a id="fig-3"></a>

### 2.3 构件协作

![研改构件接口依赖图](component-dependencies.png)

[图 3　构件间的接口调用](component-dependencies.drawio)

图 3 按用例分组展示调用方需要的能力。同名构件在不同分组中复用同一职责。图中的内部调用在 Go 进程内完成，浏览器与应用之间的 HTTP 契约另由 API 文档定义。

| 调用场景 | 调用方需要的输入与返回值 | 关键约束 |
| --- | --- | --- |
| 作业与交稿 | 作业问答、作品提交分别按作业 ID 查询开放条件、格式及截止时间 | 保存成功后才返回新版本回执，失败时原版本继续有效 |
| 分配与评阅 | 分配读取轮次规则、封存版本及内部作者标识，任务管理创建席位。反馈按任务 ID 核验归属并取稿 | 内部作者标识用于排除自评，学生响应只包含匿名信息 |
| 讨论与修订 | 讨论按评语 ID 核验可见性和原评阅人。修订读取原评语、位置及修订期限 | 回复绑定原讨论，回应关联原评语及选定修订版 |
| 漏评与补派 | 按席位 ID 核对缺额，筛选替补，替换当前任务并登记待办 | 原任务保留历史，迟交先挂起，同一席位最多计一份有效结果 |
| 修订验收 | 按作品和修订版本 ID 读取封存初稿、原评语及该版回应 | 切换修订版只切换对应回应，原评语仍定位到被评阅初稿 |

相关决策见 [ADR-003](adr/001-application-architecture.md#adr-003)。

<a id="fig-4"></a>

### 2.4 技术架构

![研改技术架构图](architecture.png)

[图 4　运行环境与构建流程](architecture.drawio)

图 4 包含运行和构建两条路径。浏览器从 Nginx 获取 Vue 静态资源，发往 `/api/` 的请求由 Nginx 转交 Go。HTTP 接入层解析身份与请求，业务层协调图 3 中的构件，基础设施层负责数据库事务、文件读写及邮件投递。构建时 Vite 生成静态文件，Web 镜像打包这些文件。GitHub Actions 在 PR 中检查代码和启动结果。

现有 [Compose 配置](../../compose.yaml) 启动 web、api 和 db，已配置数据库卷及健康检查。业务数据持久化、身份校验、私有文件卷与异步邮件为目标设计。图中的静态资源箭头表示构建产物的去向，PR 检查通过后仍需单独执行部署。

相关决策见 [ADR-004](adr/001-application-architecture.md#adr-004)、[ADR-005](adr/001-application-architecture.md#adr-005)、[ADR-006](adr/001-application-architecture.md#adr-006)、[ADR-007](adr/001-application-architecture.md#adr-007)、[ADR-008](adr/001-application-architecture.md#adr-008)、[ADR-009](adr/001-application-architecture.md#adr-009)、[ADR-010](adr/001-application-architecture.md#adr-010)。

<a id="section-3"></a>

## 3. 数据库设计

### 3.1 总体数据模型

![图 5 总体 ER 图](er-overview.png)

[图 5 总体 ER 图 - draw.io 源文件](er-overview.drawio)

以一份作品为例，提交记录保存作者与作业的关系，作品版本保存每次成功上传的文件。封存后，两个评阅席位可以指向同一版本。补派只增加任务，不增加席位。作者另交修订稿后，教师通过回应找到原意见，再沿任务和席位回到封存稿，核对修改前后的内容。

总图包含 24 张表。沿作业、提交记录、作品版本、评阅席位、评阅任务、评阅意见和修订回应可以追溯一次完整互评。图中保留主要业务关系，成员授权、操作人、版本回指和同表替代关系在各分图及约束中展开。字段类型后的问号表示允许空值。



[Issue #104](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/104) - [SRS v1.0](../requirements/SRS.md) - [CL-01](../models/class-cl-01.puml) - [CL-02](../models/class-cl-02.puml) - [PostgreSQL 17](technology-stack.md)

| 模块 | 调研 | 用例 | 验收示例 |
| --- | --- | --- | --- |
| [课程与作业要求](#requirements) | [R01](../user-stories/R01.md) | [UC-01](../requirements/SRS.md#uc-01)、[UC-02](../requirements/SRS.md#uc-02)、[UC-03](../requirements/SRS.md#uc-03) | [追溯延期前的要求](#requirement-example) |
| [交稿、封存与回执](#submissions) | [R02](../user-stories/R02.md) | [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06) | [查当前稿、封存稿和回执](#receipt-example) |
| [问题与答复](#qa) | [R03-1](../user-stories/R03-1.md)、[R03-2](../user-stories/R03-2.md) | [UC-07](../requirements/SRS.md#uc-07)、[UC-08](../requirements/SRS.md#uc-08)、[UC-09](../requirements/SRS.md#uc-09) | [检查名单外学生的权限](#visibility-example) |

**图例**　`PK` 主键，`FK` 外键，`UQ` 唯一约束，`UIX` 唯一索引。只有标注 `?` 的字段可空。连线旁标外键字段，复合外键用括号标出。两端数字表示关联条数，`*` 表示不限。

**字段约定**　所有 ID 均为 `bigint`。版本号和排序号用 `integer`，从 1 开始。`id` 为本表主键，`→` 默认引用目标表的 `id`。数据库限制删除历史记录，事务负责校验归属、权限和状态。

<a id="requirements"></a>

### 3.2 课程与作业要求

**每次更正都生成新版本。** 文件格式和评价维度分别按版本保存，同一版的多种格式共用一组维度。

![图 6 课程与作业要求 ER 图](er-course-requirements.png)

[图 6 - draw.io 源文件](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/er-course-requirements.drawio)

**数据字典（6 张表）**

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `courses` 课程 | `id`、`code text`、`name text` | `UNIQUE(code)`，每个编号对应一个教学班。 |
| `course_members` 课程成员 | `id`、`course_id → courses`、`account_id`、`role text`、`active boolean`、`can_manage_assignments boolean` | `UNIQUE(course_id, account_id)`。账号来自认证系统，角色为 `student`、`teacher` 或 `ta`。退课时停用成员，保留历史引用。 |
| `assignments` 作业 | `id`、`course_id → courses`、`allow_replacement boolean`、`draft_content jsonb?`、`current_requirement_version_id?` | 草稿与当前要求恰有一项非空。复合外键 `(id, current_requirement_version_id) → assignment_requirement_versions(assignment_id, id)`。 |
| `assignment_requirement_versions` 作业要求版本 | `id`、`assignment_id → assignments`、`version_no`、`title text`、`description text`、`deadline timestamptz`、`timezone text`、`max_size_bytes bigint`、`summary text?`、`published_by_member_id → course_members`、`published_at timestamptz` | `UNIQUE(assignment_id, version_no)`、`UNIQUE(assignment_id, id)`、`CHECK (max_size_bytes > 0)`。标题、说明和更正摘要不得为空白，首版可无摘要。 |
| `requirement_formats` 允许格式 | `requirement_version_id → assignment_requirement_versions`、`extension text` | 主键 `(requirement_version_id, extension)`。扩展名去掉前导点并转为小写。 |
| `evaluation_criteria` 评价维度 | `id`、`requirement_version_id → assignment_requirement_versions`、`sort_no`、`name text`、`description text` | `UNIQUE(requirement_version_id, sort_no)`。名称和说明均不得为空白。 |

- **首次发布**　教师须有作业管理权限。作业须设置时区、文件大小上限、至少一种格式和一个评价维度。截止时间须晚于服务器当前时间。发布成功后清空草稿，V1 生效。
- **更正**　核对作业阶段和 `baseVersion`。未传 `format` 时沿用原配置。新版生效后，旧版、已用于互评的维度和交稿记录保持不变。发布或更正失败时保留原状。
- **查看**　本班有访问权的学生只能查看当前已发布版本，截止后仍可查阅。

<a id="requirement-example"></a>

#### 验收示例一　作业延期

作业 101 从 12 月 15 日延期至 20 日。即使评价维度内容未变，新版要求 9002 也使用新维度 7002。原要求 9001 仍关联维度 7001。

<a id="submissions"></a>

### 3.3 交稿、封存与回执

**截止时封存最后一份有效稿。** 同一学生在同一作业下的所有版本共用一条提交记录。

![图 7 交稿、封存与回执 ER 图](er-submission-receipts.png)

[图 7 - draw.io 源文件](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/er-submission-receipts.drawio) - [状态图 ST-01](../models/st-01.puml) - [一致性要求 NFC-03](../requirements/SRS.md#nfc-03)

**数据字典（3 张表）**

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `submission_records` 提交记录 | `id`、`assignment_id → assignments`、`author_member_id → course_members`、`current_version_id?`、`sealed_version_id?` | `UNIQUE(assignment_id, author_member_id)`。当前稿、封存稿各自与 `id` 组成复合外键，引用 `work_versions(submission_record_id, id)`。 |
| `work_versions` 作品版本 | `id`、`submission_record_id → submission_records`、`status text`、`version_no?`、`submitted_at timestamptz?`、`file_name text?`、`file_format text?`、`file_size bigint?`、`storage_key text?`、`request_key text?` | `UNIQUE(submission_record_id, id)`、`UNIQUE(submission_record_id, version_no)`、`UNIQUE(submission_record_id, request_key)`。文件大小以字节计，须非负。 |
| `submission_receipts` 提交回执 | `id`、`work_version_id → work_versions` | `UNIQUE(work_version_id)`。每份有效交稿对应一张回执，修订稿无交稿回执。 |

`draft` 仅用于修订草稿，无正式版本号和提交时间。`submitted` 必须有完整的文件信息、版本号和提交时间，内容不可覆盖。

交稿时核对本班学生身份、作业访问权、作品归属和文件格式。文件大小不得超过上限。

- **首交与换稿**　无有效稿时可首交。换稿仅限允许替换的作业，且 `baseVersion` 必须与当前稿一致。
- **保存**　封存后拒绝交稿。服务器保存成功时间须早于截止时间。新版本、回执和当前稿引用一起写入，失败则全部回滚。
- **重试**　首交和换稿均须提供 `Idempotency-Key`。同一提交记录内，同键同内容返回原回执，同键不同内容则拒绝。
- **封存**　截止时将 `current_version_id` 复制到 `sealed_version_id`。未交稿时两者均为空。后续修订按序追加版本，原回执、当前稿和封存稿保持不变。

<a id="receipt-example"></a>

#### 验收示例二　换稿后再修订

作业 101 的提交记录 501 在截止前从 V1 换到 V2，封存后又提交修订稿 V3。

| 版本 | 作品 ID | 回执 ID | 封存后 |
| --- | --- | --- | --- |
| V1 | 601 | 701 | 历史稿，可按作品 ID 查回执 |
| **V2** | **602** | **702** | **当前稿和封存稿** |
| V3 | 603 | 无 | 修订稿，以 602 为初稿 |

**查看 SQL - 查询本人的当前稿、封存稿和回执**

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

<a id="qa"></a>

### 3.4 问题与答复

**公开问题不会扩大答复范围。** 从原问题、列表或直链查看答复，都要核对作业访问权和当前答复的可见范围。

![图 8 问题与答复 ER 图](er-qa-visibility.png)

[图 8 - draw.io 源文件](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/er-qa-visibility.drawio) - [答疑流程 SQ-02](../models/sq-02.puml)

**数据字典（5 张表）**

| 表 | 字段与外键 | 约束 |
| --- | --- | --- |
| `assignment_qa_spaces` 问答区 | `assignment_id → assignments`、`open boolean`、`closes_at timestamptz?` | 主键 `assignment_id`。每项作业至多一个问答区。开放时仅在关闭时间之前可写，未设时间则按开关控制。 |
| `assignment_qa_staff` 答疑授权 | `assignment_id → assignment_qa_spaces.assignment_id`、`member_id → course_members` | 主键 `(assignment_id, member_id)`。撤销授权时保留历史答复。 |
| `assignment_questions` 问题 | `id`、`assignment_id → assignment_qa_spaces.assignment_id`、`asker_member_id → course_members`、`content text`、`identity_mode text`、`scope text`、`asked_at timestamptz` | 正文不得为空白。身份为 `real` 或 `anonymous`。可见范围默认为 `asker_teachers`，获准公开后为 `class`。 |
| `assignment_answers` 答复版本 | `id`、`question_id → assignment_questions`、`version_no`、`published_by_member_id → course_members`、`content text`、`unified boolean`、`scope text`、`is_current_answer boolean`、`published_at timestamptz` | `UNIQUE(question_id, version_no)`。正文不得为空白。对 `is_current_answer` 为真的行按 `question_id` 建唯一索引。 |
| `answer_visibility_members` 指定学生 | `answer_id → assignment_answers`、`member_id → course_members` | 主键 `(answer_id, member_id)`。名单随答复版本保存。 |

作业发布后，本班有访问权的学生可在问答区开放期间提问。仅获授权的教师或助教可答复。关闭后仍可按权限查阅。

| 对象 | 学生可见范围 |
| --- | --- |
| 原问题 | 提问者可查看正文和状态。其他同学只看本班公开问题，按设置显示姓名或“匿名提问”。 |
| 普通答复 `asker_teachers` | 仅提问者可在原问题下查看当前答复。 |
| 统一答复 `class` / `students` | 全班或本版名单内的学生可查看公开摘要、当前答复、更新时间及统一标记。隐藏提问者身份、身份设置和名单。 |

仅指定答复（`students`）保存名单。名单必须包含提问者，每名学生都须是本班有效成员且有作业访问权。更正时在同一事务中切换答复版本和名单，失败则保留原版。

<a id="visibility-example"></a>

#### 验收示例三　缩小答复范围

学生 21 在作业 101 下提出公开问题 302。教师将答复 400 从全班可见改为指定可见，另一条答复 401 仍对全班开放。

| 操作 | 预期结果 |
| --- | --- |
| 只选 22 | 缺少提问者 21，更正失败，400 仍有效。 |
| 选择 21、22 | 新版 402 生效。21、22 可读 401 和 402，旧链接 400 对所有学生失效。 |
| 名单外的学生 23 打开列表或直链 | 列表只显示 401，直链 402 不返回正文。 |

**查看 SQL - 查询学生可见的统一答复**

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

### 3.5 互评分配、补派与审计

![图 9 互评任务与席位](er-review-allocation.png)

[图 9 互评任务与席位 - draw.io 源文件](er-review-allocation.drawio)

轮次确定评阅规则，席位表示一份作品需要收到的一份有效评阅，任务记录具体由谁完成。补派保留原任务，按席位统计完成数。成员类外键统一引用同一课程的 `course_members.id`。

| 表 | 字段与类型 | 业务约束 |
| --- | --- | --- |
| `review_rounds` 互评轮次 | `id bigint`、`assignment_id bigint`、`requirement_version_id bigint`、`reviewer_count integer`、`review_due_at timestamptz`、`feedback_release_at timestamptz`、`status text` | 每份作业按轮次冻结要求版本、人数和期限。 |
| `review_slots` 评阅席位 | `id bigint`、`round_id bigint`、`sealed_version_id bigint`、`slot_no integer`、`effective_task_id bigint?` | 轮次、封存稿和席位序号联合唯一。有效任务必须属于本席位。 |
| `review_tasks` 评阅任务 | `id bigint`、`slot_id bigint`、`reviewer_member_id bigint`、`replaces_task_id bigint?`、`due_at timestamptz`、`status text` | 原任务与替补任务关联同一席位，替补记录保留前任任务编号。 |
| `notification_jobs` 邮件待办 | `id bigint`、`task_id bigint`、`attempts integer`、`status text`、`last_error text?` | 重试更新原待办的次数和错误信息。 |
| `slot_actions` 席位操作 | `id bigint`、`slot_id bigint`、`task_id bigint`、`operator_member_id bigint`、`action text`、`reason text`、`created_at timestamptz` | 操作记录只追加，任务和席位必须匹配。 |
| `identity_audits` 身份查询审计 | `id bigint`、`task_id bigint`、`operator_member_id bigint`、`reason text`、`created_at timestamptz` | 查询前检查独立的身份查询权限，保留查询依据。 |

| 业务操作 | 写入与约束 | 验收示例 |
| --- | --- | --- |
| 分配任务 | 发布时复核人数并排除自评。轮次、封存稿和席位序号联合唯一，同一人不能在同一轮重复评阅同一稿件。 | 每稿需两人时，只有一名合格评阅人则整批不发布。 |
| 补派与迟交 | 在同一席位下新增任务，保留旧任务及替代关系。有效任务引用可为空，非空时必须属于本席位。处置迟交时锁定席位并记录操作者、理由和时间。 | 原评阅人迟交、替补已评时，即使两人各写多条意见，也只计一个有效席位。 |
| 通知 | 分配与通知待办同事务提交。投递失败仅重试原待办。 | 邮件失败重试后，任务编号和席位数均不变。 |

### 3.6 匿名反馈、讨论与修订

![图 10 反馈与修订](er-feedback-revision.png)

[图 10 反馈与修订 - draw.io 源文件](er-feedback-revision.drawio)

一项任务可以产生多条评语，每条评语有独立的讨论记录。回应通过评语编号和修订版本编号同时确定修改依据与修改结果。讨论消息不计入评阅完成数。

| 表 | 字段与类型 | 业务约束 |
| --- | --- | --- |
| `review_feedback` 评阅意见 | `id bigint`、`task_id bigint`、`criterion_id bigint`、`content text`、`source_location jsonb` | 对应轮次的评价维度，定位指向该席位的封存稿。 |
| `discussion_messages` 讨论消息 | `id bigint`、`feedback_id bigint`、`sender_member_id bigint`、`content text`、`sent_at timestamptz` | 发送人必须有该条评语的讨论权限。 |
| `revision_versions` 修订版本 | `id bigint`、`work_version_id bigint`、`base_sealed_version_id bigint`、`status text` | 修订文件唯一，基准稿与修订文件属于同一提交记录。 |
| `revision_responses` 修订回应 | `revision_id bigint`、`feedback_id bigint`、`decision text`、`explanation text`、`revised_location jsonb?` | 修订版本与意见编号组成联合主键。 |

| 业务操作 | 写入与约束 | 验收示例 |
| --- | --- | --- |
| 匿名讨论 | 消息关联单条意见，发送人以课程成员编号内部留存。每次读写均校验讨论权限，学生端隐藏对方身份。 | 其他评阅人即使拿到该意见编号也不能查看私有讨论。 |
| 修订回应 | 每个修订版本对每条意见最多保存一份回应。原意见始终定位封存稿，修改位置属于当前修订稿。 | 切换到上一版时展示该版的回应和定位，初稿回执不变。 |

### 3.7 跨模块引用

#### 互评与修订的外键约束

| 引用 | 一致性要求 |
| --- | --- |
| `review_rounds.assignment_id → assignments.id` | 作者、评阅人和操作人均引用 `course_members.id`，且与作业同属一门课程。 |
| `review_rounds.requirement_version_id → assignment_requirement_versions.id` | 轮次冻结的要求版本必须属于本作业。 |
| `review_feedback.criterion_id → evaluation_criteria.id` | 维度必须属于轮次冻结的要求版本。 |
| `review_slots.sealed_version_id → work_versions.id` | 通过提交记录核对作业、作者和封存稿。 |
| `revision_versions.work_version_id`、`base_sealed_version_id` | 分别引用同一提交记录的修订稿和封存稿。修订稿与交稿回执互斥。 |

**接口字段映射**

ID 用 `int64`，版本号用 `int32`。时间按 UTC 输出，另保留展示时区。

| 对象 | 映射 |
| --- | --- |
| 作业 | 草稿按 `AssignmentDraftInput` 保存，`currentRequirementVersionId` 为空，展示版本号 0。首发人和时间取 V1，更新时间与摘要取当前版。 |
| 文件 | `allowedExtensions` 取自 `requirement_formats`，`maxSizeBytes` 对应 `max_size_bytes`。`fileName`、`fileSize`、`submittedAt` 取自 `work_versions` 的 `file_name`、`file_size`、`submitted_at`。 |
| 版本 | 作品的 `isCurrent` 由当前稿引用判定，答复的 `isCurrent` 取 `is_current_answer`。 |
| 答疑 | 有当前答复时问题为 `answered`，否则为 `pending`。`publishedAt` 和 `updatedAt` 分别取首版和当前版答复的发布时间。 |

<a id="section-4"></a>

## 4. 接口设计

[统一入口](api/openapi.yaml) | [作业、答疑与提交](api/course-submission.yaml) | [互评、补派与修订](api/review-revision.yaml)

统一入口采用 OpenAPI 3.0.3。前端通过同源会话 Cookie 访问接口，写请求校验来源。契约统一使用 UTC 时间、64 位整数 ID 和 multipart 文件上传。接口按以下流程衔接。

| 阶段 | 接口职责 | 交给下一阶段的数据 |
| --- | --- | --- |
| UC-01 至 UC-09 | 发布及更正要求、提问答复、提交或替换文件、核对回执 | 作业与要求版本、有效提交及封存版本 |
| UC-10 至 UC-17 | 检查人数并发布任务、读取匿名作品、提交定位意见、追问和回复 | 任务编号、评语编号、封存版本与原文定位 |
| UC-18 至 UC-19 | 查询漏评进度、补派及处理迟交 | 补派结果、原任务与替补任务的处理状态 |
| UC-20 至 UC-23 | 逐条回应、提交修订、验收与版本对照 | 所选修订版本及其与原评语的对应关系 |

总入口以固定提交 `d609213` 远程引用课程与提交契约，解析时需要联网。互评与修订契约使用同目录文件。联调前需核对两份示例中 V2 对应的要求与维度编号，避免把不同版本的数据拼在一起。

以下列出 41 个操作，点击操作名可查看请求参数、响应结构与样例。契约描述预期行为，当前尚未完成业务实现。

| 约定 | 调用方与服务端的约束 |
| --- | --- |
| 身份与权限 | 使用 HttpOnly 的 `SESSION` Cookie，写操作验证 Origin。互评管理权限不能替代身份查询或私有讨论权限。 |
| 时间与编号 | 时间按 RFC 3339 UTC 传输，界面按作业时区显示。ID 为 int64，前端须避免数值精度损失。版本号为 int32，定位从 1 起算。 |
| 文件与匿名 | 上传字段为 `file`。每次下载重新鉴权。学生读取对方作品时使用匿名下载名，响应中排除真实身份、原文件名、存储路径及审计字段。 |
| 重试 | 支持幂等键的操作按用户和资源隔离。相同请求重放前重新鉴权，成功后返回原结果。同键异参返回 409。 |
| 错误响应 | 返回 `code`、`message` 和可选的 `details`。400 表示参数或前置条件错误，401 表示未登录，403 表示无权操作，404 表示不存在或不可见，409 表示状态冲突。 |
| 文件异常 | 413 表示超过大小限制，415 表示类型不支持。互评契约另以 500 表示写入失败、503 表示文件暂不可读。 |

### 4.1 作业要求

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [查看本班已发布作业列表（UC-03）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L58) | `GET /api/courses/{courseId}/assignments` | 学生仅能看到本班已发布作业；草稿与跨班作业不出现在列表中。 |
| [创建作业草稿（UC-01 前置）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L90) | `POST /api/courses/{courseId}/assignments` | 教师在指定班级下创建草稿。草稿对班级学生不可见，直到调用发布接口。 |
| [查看作业当前要求（UC-03）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L166) | `GET /api/assignments/{assignmentId}` | 返回当前有效版本及最近一次更正的更新时间与摘要。草稿、跨班作业和不存在的作业统一返回 404，不泄露正文。 |
| [保存作业草稿（整体替换，UC-01 前置）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L223) | `PUT /api/assignments/{assignmentId}` | 仅允许保存未发布草稿，请求体为草稿的完整内容。已发布作业的字段变更必须通过 UC-02 的修订接口。 |
| [发布作业（UC-01）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L270) | `POST /api/assignments/{assignmentId}/publish` | 校验必填项、评分维度说明与截止时间，保存要求 V1、发布人和发布时间后向本班学生开放。任一项不通过时草稿保持原状。 |
| [查看要求版本历史（UC-02）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L341) | `GET /api/assignments/{assignmentId}/revisions` | 按版本倒序返回历次发布与更正的要求内容，供教师追溯 V1 等历史版本。学生无权查看历史版本，只通过作业详情读取当前版本。 |
| [更正已发布要求（UC-02）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L391) | `POST /api/assignments/{assignmentId}/revisions` | 生成新的要求版本并保留原版本。必须以 `baseVersion` 声明所基于的版本；互评已引用的评价维度及其说明不可修改。更正不改变学生提交、封存记录和已有评阅任务的引用。 |

### 4.2 作品提交

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [首次提交作品（UC-04）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L488) | `POST /api/assignments/{assignmentId}/submissions` | 以服务器保存成功时间判定截止。成功返回回执并形成作品 V1；本人已有有效提交时应改用替换接口。相同 `Idempotency-Key` 重放返回原回执，不新增版本。 |
| [替换已提交作品（UC-05）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L585) | `POST /api/submissions/{submissionId}/versions` | 生成新版本并设为当前最终版本，原文件、版本和时间留存。已截止、已封存或不允许替换时拒绝；`baseVersion` 与当前版本不一致时返回 409 要求重新核对。 |
| [查看本人提交的历史版本（UC-05、UC-06）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L681) | `GET /api/submissions/{submissionId}/versions` | 按版本倒序返回本人该次提交的历次文件与时间，用于核对替换后仍保留的 V1。其他学生访问时拒绝。 |
| [核对本人提交回执（UC-06）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L744) | `GET /api/assignments/{assignmentId}/submissions/me` | 返回当前提交的版本、文件名、服务器时间与状态；作业封存后额外返回互评采用的封存版本。无有效提交时返回 404，由页面显示「未提交」。 |

### 4.3 作业问答

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [查看问题列表（UC-07、UC-08）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L801) | `GET /api/assignments/{assignmentId}/questions` | 学生返回本人问题以及本人已公开给全班的问题；获答疑权限的教学人员返回全部问题，可按状态筛选。公开问题按提问者选择显示姓名或「匿名提问」，不返回学号与账号标识。 |
| [提交作业疑问（UC-07）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L857) | `POST /api/assignments/{assignmentId}/questions` | 校验课程成员资格、作业访问权和问答开放状态后创建「待答复」问题。正文为空、问答关闭或非本班学生时拒绝，且不创建问题。 |
| [设置问题是否向同学公开（UC-07）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L938) | `PATCH /api/questions/{questionId}/visibility` | 仅提问者本人可操作。改为 `class` 后，本班有作业访问权的学生可在问题列表看到该问题：实名提问显示姓名，匿名提问显示「匿名提问」，不返回学号与账号标识。改回 `asker_teachers` 后恢复为仅提问者与授权教学人员可见。问答关闭后不允许再修改。 |
| [发布统一答复（UC-08）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L1023) | `POST /api/questions/{questionId}/answers` | 保存答复正文、可见范围、发布时间与统一答复标记，作为该问题当前有效答复。与 OD-03 的 `assignment_answers` 一致：每次发布追加一条答复并把`is_current_answer` 置为 true，原答复保留为历史（同一问题至多一条当前）。未标记为统一答复的普通答复按默认范围（提问者与授权教学人员）生效。发布失败时已有答复保持不变。 |
| [查看可见统一答复（UC-09）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L1132) | `GET /api/assignments/{assignmentId}/answers` | 按班级成员资格、作业访问权和答复可见范围逐条过滤，只返回 `isCurrent`为 true 的当前有效答复。返回内容不含提问者身份；无可见答复时返回空数组，页面据此显示空状态。 |
| [通过直链查看单条答复（UC-09）](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/course-submission.yaml#L1176) | `GET /api/answers/{answerId}` | 直链访问同样执行班级、作业访问权与可见范围检查。名单外学生、跨班学生返回 403 且不含正文；答复不存在时返回 404。 |

### 4.4 互评与讨论

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [设置人数与期限并检查](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L41) UC-10 | `PUT /api/assignments/{assignmentId}/review-check` | 教师或本作业互评管理助教；交稿截止且名单封存后执行，仅存配置不创建任务。人数不足仍以 200 返回 valid=false 和上限。已发布配置不可变。 |
| [整批分配并发布互评](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L74) UC-11 | `POST /api/assignments/{assignmentId}/review-publication` | 教师或互评管理助教；锁轮次重读配置、候选名单和固定要求版本。排除自评、重复分配，任务量均衡；整体失败全部回滚。每作业一轮，不同键或并发重复发布返回已发布同一结果 200。 |
| [查看本人任务](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L108) UC-12 | `GET /api/assignments/{assignmentId}/review-tasks/me` | 本班学生，只返回本人已发布任务；未发布或无任务为 []。 |
| [查看本人匿名任务详情](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L128) UC-12 | `GET /api/review-tasks/{taskId}` | 仅任务本人；每次详情与文件读取均核验分配关系。 |
| [核对身份并留审计](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L146) UC-13 | `POST /api/assignments/{assignmentId}/review-identity-queries` | 教师或另获本作业身份权限的助教；进度权限不包含身份权限。查询和持久化审计成功后才返回身份；不向学生复用此模型。 |
| [提交评语](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L171) UC-14 | `POST /api/review-tasks/{taskId}/feedback` | 仅任务本人；正常提交保存时须早于 dueAt。已 replaced 的原任务迟交允许保存 late_pending，永不自动计数。一个任务可提交多条维度意见，席位计数最多一份有效结果；后续意见不增加份数。 |
| [查看按维度和位置组织的反馈](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L202) UC-15 | `GET /api/submissions/{submissionId}/feedback` | 仅作者，返回已到发布时间的有效及历史公开反馈，以 isEffective 区分；无反馈 []。切换修订版不改变原定位。历史意见的讨论与回应保留，不再计入席位数。 |
| [查看反馈及封存定位](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L216) UC-15 | `GET /api/feedback/{feedbackId}` | 仅作者、该反馈评阅人或有该作业反馈权限的教学人员；作者须等反馈发布。位置不可用时明确返回 unavailable 与 excerpt。 |
| [查看私有评语讨论](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L230) UC-16、UC-17 | `GET /api/feedback/{feedbackId}/messages` | 仅作者、对应评阅人及有私有讨论权限的教学人员；教师与助教权限独立核验；其他评阅人拒绝。学生响应仅匿名标识。 |
| [追问或回复](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L247) UC-16、UC-17 | `POST /api/feedback/{feedbackId}/messages` | 作者发起 question；对应有效任务评阅人 reply 已有同串作者追问。反馈须已发布，保存时早于 discussionCloseAt。教学人员仅按授权查看，不代学生回复。 |

### 4.5 补派与通知

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [查看漏评清单](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L282) UC-18 | `GET /api/assignments/{assignmentId}/missing-reviews` | 教师或互评管理助教；按有效席位结果统计，到期且未完成才列出。无漏评 []；不得把意见条数当评阅份数。 |
| [为缺评席位补派](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L302) UC-19 | `POST /api/review-slots/{slotId}/reassignments` | 教师或互评管理助教。轮次→席位锁下核对 expectedTaskId；新任务、原任务 replaced、补派日志和邮件待办同事务提交。无候选全部不变；邮件异步失败不撤回站内任务。并发新键遇到过时任务返回 409。 |
| [查看补派历史](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L334) UC-19 | `GET /api/review-slots/{slotId}/reassignments` | 教师或互评管理助教；仅任务编号与时间，不返回原评阅人身份。身份核对走独立审计入口。 |
| [查看待处理迟交意见](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L354) UC-19 | `GET /api/assignments/{assignmentId}/late-feedback` | 教师或互评管理助教；仅 late_pending，不计有效数。 |
| [采纳或舍弃迟交](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L368) UC-19 | `PUT /api/feedback/{feedbackId}/late-decision` | 教师或互评管理助教；锁轮次与席位，核对 expectedEffectiveFeedbackId。仅处理 late_pending；采纳在同一席位切换唯一结果，替补历史不删除。已公开的旧反馈继续可读，isEffective=false，其讨论与修订回应链保留；新反馈若已到发布时间则同事务发布，否则等原定时间。作者列表含已公开历史意见，以isEffective 区分。本公开切换策略为待 OD-03 评审的设计提案。 |
| [查看邮件投递状态](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L404) UC-19 | `GET /api/reassignments/{reassignmentId}/notification` | 教师或互评管理助教；不返回收件地址及邮件供应商敏感错误。 |
| [重试原邮件待办](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L418) UC-19 | `POST /api/reassignments/{reassignmentId}/notification-retry` | 教师或互评管理助教；异步重试同一条待办，锁租约避免并发发送，不创建任务或补派记录。供应商可能重复投递，使用补派 ID 作供应商幂等键（若支持）。 |

### 4.6 修订与对照

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [上传独立修订草稿](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L444) UC-21 | `POST /api/submissions/{submissionId}/revision-drafts` | 仅作者；封存稿存在且修订窗口开放。文件一经保存不覆盖；换文件创建新草稿，回应不自动沿用，须按新文件重新核对位置。草稿不成为有效修订，失败保留先前有效版本。 |
| [保存本版反馈回应](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L502) UC-20 | `PUT /api/revision-versions/{revisionVersionId}/responses/{feedbackId}` | 仅作者且目标为草稿、修订窗口开放；评语已发布并属于本提交的封存稿。业务键为修订版+反馈；重复 PUT 覆盖同一草稿回应。已提交版本回应不可改。保存失败原记录保持。 |
| [确认提交修订稿](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L535) UC-21 | `POST /api/revision-versions/{revisionVersionId}/submit` | 仅作者；锁提交和草稿，重核文件、窗口和全部回应位置。未回应意见列于 unansweredFeedbackIds，不自动阻止提交。确认固定本版文件与回应，生成独立有效版本，不改变封存稿、原回执或反馈定位。重复提交同一草稿返回原结果。 |
| [列出可选修订版本](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L561) UC-21、UC-22、UC-23 | `GET /api/submissions/{submissionId}/revision-versions` | 作者可看本人草稿及已提交版；教师和获修订查看权限助教只读已提交版。评阅人无修订读取权。 |
| [按所选版本核对修订](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L581) UC-20、UC-22 | `GET /api/revision-versions/{revisionVersionId}` | 作者本人、教师或本作业有修订查看权限的助教。教学人员仅读已提交版；讨论内容另受私有讨论权限约束。最终验收由教师负责，本接口不自动评分或判定未采纳失败。 |
| [对照封存初稿与指定修订版](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L599) UC-23 | `GET /api/revision-versions/{revisionVersionId}/comparison` | 教师或本作业有修订查看权限助教；baseVersionId 必须是该提交的封存稿，禁止跨作品对照。纯文本标增改删，PDF 并排，其他格式提供文件及定位；读取失败不得伪装无差异。 |

### 4.7 受保护的文件读取

| 操作 | 方法与路径 | 处理规则 |
| --- | --- | --- |
| [鉴权读取作品文件](https://github.com/CasttiFlorenz/software-engineering-course-design/blob/main/docs/design/api/review-revision.yaml#L638) UC-12、UC-15、UC-22、UC-23 | `GET /api/work-versions/{versionId}/file` | 每次读取重新鉴权：作者本人；评阅人仅读本人任务关联的封存稿；教师及获修订查看权限助教按范围读取。学生下载对方文件以 work-匿名编号 命名，不含原始文件名、成员 ID、存储路径；Cache-Control private,no-store。禁止无鉴权静态地址。教学人员不得借文件接口读取未提交修订草稿。 |

<a id="section-5"></a>

## 5. 跨模块设计核对表

| 业务动作 | 核对的数据与接口 | 可观察的结果 |
| --- | --- | --- |
| 指定人员读取答复 | 作业、成员、答复及授权名单，列表与详情使用同一授权条件 | 名单外同学通过直链也读不到正文 |
| 替换作品后封存 | 提交记录、版本和回执，交稿与查询返回相同的有效版本 | 替换失败时旧稿仍有效，截止后重试不改变封存稿 |
| 发布与补派 | 作业轮次、席位、任务和分配日志，重复请求的处理规则 | 一轮只产生一套任务，同一席位最多一份有效结果 |
| 处理迟交 | 原任务与替补任务共用席位，迟交意见有独立处理状态 | 待处理意见不自动计数，处置后可核对操作记录 |
| 修订与对照 | 意见引用封存稿，回应引用指定修订版 | 切换修订版后仍可回到正确的原评语位置 |

<a id="section-6"></a>

## 6. 评审记录

| 待决事项 | 建议核对方式 | 结论 |
| --- | --- | --- |
| 替补已评时是否允许采纳迟交意见 | 用同一席位同时存在两条反馈的样例确认计数及作者可见范围 | 待讨论 |
| 文件支持范围及匿名处理 | 分别检查纯文本、PDF 和其他允许格式的原件、元数据和反馈定位 | 待讨论 |
| 私有文件卷与恢复策略 | 确认数据库和原件的备份、恢复与缺失文件处理 | 待讨论 |
