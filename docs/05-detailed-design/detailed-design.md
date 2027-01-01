# 研改 - 详细设计规约与迭代计划

**版本** v1.5 | **状态** 待文档评审，待课程签字 | [变更记录](../CHANGELOG.md#assignment-draft-version)

本规约分为构件设计、部署设计、迭代计划与验收标准三章。

<a id="components"></a>

## 1. 构件设计

研改采用模块化单体架构。浏览器通过 HTTP 访问应用，应用内部通过 Go 接口协作。第 1.22 节列出本版契约的 53 个 HTTP 操作。各构件的内部方法、参数和返回值用于指导实现，不直接作为对外响应格式。

### 1.1 构件职责与接口边界

![分层架构与业务构件](../04-high-level-design/architecture/business-modules.png)

图 A　角色入口、应用域与基础设施。六组业务功能分别维护自己的数据，其他构件通过接口提交变更请求。

![构件协作与主要接口](../04-high-level-design/architecture/component-dependencies.png)

图 B　构件协作关系。作业管理与作业答疑分别处理要求版本和问答内容。互评组织、漏评补派和迟交裁决共用席位管理接口，只有任务管理服务能够替换当前任务或确认有效结果。

| 概要设计职责 | 细化后的设计对象与写入范围 | 对外提供的能力 | 实现章节 |
| --- | --- | --- | --- |
| 应用入口 | SessionService 管账号与会话，AccessPolicy 管授权，HTTP 处理器只负责协议转换 | 当前身份、授权判定、统一错误 | 认证、授权 |
| 作业与答疑 | AssignmentService 维护要求版本，QAService 维护问题、答复及可见范围 | 查询规则、发布答复、按访问者筛选 | 管理、问答 |
| 交稿与封存 | SubmissionService 管理提交、作品版本、回执和封存引用 | 按提交查询版本、按作业取得封存清单 | 提交 |
| 互评组织 | RoundService 生成轮次，SlotService 独占席位、当前任务和有效结果 | 分配、核验、替换和确认有效评阅 | 互评分配 |
| 匿名评阅与讨论 | ReviewView 过滤身份，FeedbackService 维护意见，DiscussionService 维护消息，IdentityAudit 记录实名查询 | 读取匿名稿、定位评语、追问和受控核查 | 访问、意见、讨论、审计 |
| 漏评与补派 | ReassignmentService 维护补派历史，LateDecisionService 维护处置记录。两者都调用 SlotService | 查询缺口、指定替补、裁定迟交 | 补派、迟交 |
| 修订与验收 | RevisionService 维护修订版本、回应及定位，ComparisonService 只读对照 | 关联原意见，读取指定两版 | 回应、对照 |
| 基础设施域 | UnitOfWork 管事务，FileStore 管文件，Scheduler 管触发，MailSender 管投递 | 仅通过各构件需要的最小接口调用 | 公共能力、文件、投递 |

**接口约定**　下文内部操作省略公共参数 `ctx context.Context`、已验证的 `actor Actor` 和末尾的 `error`。后台扫描以服务身份调用，不伪造用户会话。`ID` 为正 int64，`Instant` 为 UTC 的 time.Time，`?` 表示可空，`[]` 表示有序集合。输入命令不接受客户端指定操作者。业务对象在 Go 进程内按值传递，跨构件只交换标识或不可变快照。内部方法与第 1.22 节 HTTP 操作分别命名，HTTP 不直接序列化数据库记录。

### 1.2 事务与运行约束

身份来自会话，调用者不能通过请求体指定自己是教师。写请求检查来源。涉及课程资源时再检查课程成员资格、作业授权及目标资源归属。向学生返回白名单字段，隐藏真实身份、原始文件名、存储键和审计数据。上传前提醒用户去除文件内容中的署名。

写入采用 UTC 服务端时间。凭据、会话令牌、验证码及一次性展示结果不进入通用重放记录。对契约明确支持幂等键的业务操作，先鉴权再读取幂等结果，按调用者、方法、资源和请求键隔离，保存请求摘要及成功响应。同键同参重放首次结果，同键异参拒绝。幂等记录与业务写入同事务提交，不能只保存在内存中。对于契约尚未定义的请求键或错误码，先更新契约再对外提供。

**落库前核对**　概要图把有效任务画在席位上，领域字典使用 review_slot_results 表。建议物理实现采用后者，由 slot_id 主键保证唯一，按 feedback_id 追溯任务。禁止同时维护两个可写的有效结果来源。迁移前 核对并统一总图、字典及契约，保留评审决定。

<a id="runtime"></a>

### 1.3 公共构件的接口与活动

| 公共构件 | 输入与结果 | 调用次序和失败处理 |
| --- | --- | --- |
| 浏览器内的工作台 | `Load(courseID, resourceID) → ViewState` | 先恢复会话。受限会话按激活阶段提供改密或验邮入口，允许退出，普通会话再加载课程与资源。学生工作台区分本人作品和受派任务，教师工作台显示全班汇总，助教按当前作业授权显示操作。切换资源撤销旧请求，丢弃迟到的响应。写入期间禁用重复点击，只有拿到服务端确认才刷新列表。 |
| API 入口 | `Handle(Request) → Response` | 生成请求号，限制报文大小，除登录和自助找回外，受保护入口解析会话并检查受限标记。涉及课程资源的操作反查课程，再调用权限策略。参数错误定位到字段，冲突返回可刷新提示。失败响应不得包含栈、文件键、原始账号或其他成员的存在性。 |
| 数据访问与事务 | `WithinTx(ctx, fn(Tx) error) error` | 调用方开启事务，各存储接口共享同一 Tx。按作业、轮次、席位、任务顺序锁定涉及的行，同类按 ID 升序。回调失败回滚；提交结果未知时按业务键复查。事务中不调用外部邮件或等待上传。 |
| 定时任务 | `RunDue(now Instant, limit int) → ScanResult` | 服务启动及每次触发时按到期时间和主键分页查询。封存、发布反馈、领取邮件分别在短事务中复查状态。单项失败保留可处理状态，记录请求号，继续下一项；下次从数据库重新选取到期项。 |
| 私有文件卷与投递适配器 | `Open(key) → ReadCloser`，`Send(key, msg) → providerID` | 文件键仅由后端解析，下载前执行当前权限判断。发信密钥仅注入 Go 进程，连接超时与业务请求分开处理。投递失败不能反向撤销已生效的任务。 |

**跨构件消息顺序**　方括号是执行条件。失败时停止后续步骤，已提交的业务结果仅由独立的补偿操作改变。

| 场景 | 消息与结果 | 必须保持的条件 |
| --- | --- | --- |
| 交稿 | [有权提交] 1. 入口向作业管理读取规则；2. 文件存储返回对象键与摘要；3. 提交服务在事务内复核规则并生成回执；4. 工作台按回执查询版本 | 任何失败都不能使未确认的文件成为当前稿 |
| 评阅 | [任务归本人] 1. 任务管理返回席位和封存版本；2. 匿名访问构造视图；3. 反馈服务验证定位并写入意见；4. 任务管理确认有效结果 | 第 3、4 步共用事务。身份审计单独授权，匿名视图不携带实名映射 |
| 补派 | [席位到期且缺评] 1. 补派服务选择候选；2. 任务管理比较并替换当前任务；3. 保存补派记录和通知待办；4. 提交后投递 | 第 2、3 步任一失败则整体回滚；第 4 步可单独重试 |
| 修订 | [本人已发布反馈] 1. 查询原评语及封存版本；2. 保存修订草稿与回应；3. 确认提交并冻结回应；4. 验收方指定修订版读取差异 | 切换版本后不沿用上一版的定位或回应 |

<a id="component-01"></a>

### 1.4 身份认证

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | login:string、password:string、课程 ID、成员名单或邮箱验证请求 |
| 输出（out） | 会话标识、到期时间、激活阶段；导入返回逐行结果 |
| 操作与协作顺序 | ImportMembers → Login → ChangePassword → ConfirmBinding → Resolve；Logout 撤销会话 |
| 核心数据 | Account{login string, activationState enum, active bool}；Session{accountID ID, restricted bool, expiresAt Instant, revokedAt Instant?} |
| 内部操作 | `Login(login, password) → SessionView` |
| 处理活动 | 验证凭据和启用状态，轮换会话，按激活阶段决定可用操作。退出时撤销当前会话。 |
| 边界验证 | 同时打开两个页面，改密后用旧页面提交，必须被拒绝。 |

#### 1.4.1 账号生命周期与成员维护

[#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) 对应 [UC-24 至 UC-29](../02-requirements/SRS.md#uc-24)。[数据字典](../04-high-level-design/high-level-design.md#identity)定义持久化字段，[接口契约](../04-high-level-design/api/identity.yaml)约束请求与响应。正式初始化只创建课程与教师，不开放自助注册或自选角色。按 [#128](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/128) 另设测试导入命令，准备教师 T、助教 H 和 J、本班学生 A 至 E、外班学生 X 共九个虚构账号和两份作业。重复导入不覆盖凭据和权限。

| 操作与负责方 | 输入与结果 | 执行步骤与异常 |
| --- | --- | --- |
| 教师录入或导入学生 | `ImportMembers(courseID, rows []MemberRow) → ImportReport`。单个录入复用同一校验。CSV 为 UTF-8，表头 `login,name`，首条数据从第 2 行开始。 | 核对本课教师资格。学号按文本保留前导零。文件格式或表头错误时整批拒绝。缺项、文件内重复行、同号姓名冲突按行号返回原因，其他有效行独立提交。 |
| 创建或复用身份 | `Enroll(courseID, login, name) → Enrollment`。结果区分新建账号、关联本课、已有成员。 | 按登录名唯一、课程与账号联合唯一写入，竞争时重查。新生取得独立临时密码，保存哈希并设置 `activation_state=must_change`。已有账号仅补课程关系。重入本班复用已停用的学生关系，角色冲突交教师核对，不覆盖密码、邮箱和其他授权。 |
| 首次改密 | `ChangePassword(current, next) → SessionView` | 核验临时密码，拒绝沿用。写入新哈希、置为 `pending_email`、作废旧会话与验证码，签发仅可验邮的受限会话。失败回滚。 |
| 日常改密 | `ChangePassword(current, next, verificationId, code) → SessionView` | 普通会话核对当前密码及发往登记邮箱的改密码。校验、消费、替换哈希、作废全部旧会话和其他验证码、签发新普通会话在同一事务完成。 |
| 教师重发临时密码 | `ResetTemporary(courseID, memberID) → OneTimeSecret` | 锁内复核本课有效教师、有效学生、未激活且无已验证地址。重置为 `must_change`，撤销旧会话和在途验证码。若激活先提交，拒绝重置。 |
| 教师移除 | `RemoveMember(courseID, memberID) → Result` | 仅停用目标学生的本课关系。下次请求重新检查资格，保留账号、其他课程和历史提交。 |
| 成员个人中心 | `Profile() → ProfileView` | 普通会话只读本人姓名、学号或工号、课程、角色与已验证邮箱。拒绝额外写入字段。换绑须同时确认原址和新址，见[第 1.17 节](#identity-mail)。 |
| 忘记密码 | `RequestPasswordRecovery(login)`、`ConfirmPasswordRecovery(login, code, newPassword)` | 登录页只接受登录名，不询问绑定状态。由服务端确定收件地址。验证成功后撤销全部会话和验证码，返回 204，回登录页使用新密码。 |

**一次性展示**　新建账号及教师重置成功后，只有获权教师能在本次响应看到独立临时密码，私下交给本人。名单查询、重复导入和刷新不再返回。导入结果只对成功创建的行附带临时密码。凭据、令牌和验证码不进入日志、重放记录、导出、浏览器持久存储和验收材料，账号响应禁止缓存。

#### 1.4.2 会话与请求处理

后端 `internal/identity` | 前端 `web/src/features/session`

**服务端处理**　`Login` 核实启用状态及凭据，登录时轮换随机标识。`Resolve` 按令牌摘要恢复会话，检查账号启用、未撤销和 `now < expires_at`。每次请求从账号记录核对激活状态，不能仅凭前端标志放行。`Logout` 撤销当前会话。写操作验证 Origin。SESSION 使用 HttpOnly、Secure 和 SameSite=Lax，服务端仅保存令牌摘要。

| 激活阶段 | 允许的操作 | 转换条件 |
| --- | --- | --- |
| `must_change` | 查询会话、首次改密、退出 | 改密成功转入 `pending_email`，旧密码立即失效 |
| `pending_email` | 查询会话、申请与确认激活码、退出 | 以新密码重新登录仍留在本阶段。验邮成功后轮换会话并进入 `active` |
| `active` | 按课程资格访问业务功能、改密、换绑 | 必须有已验证地址。停用账号不因激活而恢复权限 |

**实施归属**　#133 在 #167 原分支补齐存量迁移、旧会话撤销及 #130 已交付的会话接口扩展。客户端仅按 activationState 判定阶段，旧布尔字段只作兼容。#135 负责本课未激活且无已验证邮箱的有效学生临时密码重发。

**存量迁移**　首次改密标记优先。其他账号有已验证地址时置为已激活，否则进入待绑。切换时清除旧会话和旧用途不明的验证码，保留密码哈希、成员资格和作品归属。演示账号和预置教师同样执行此规则。

| 入口 | 成功行为 | 失败行为 |
| --- | --- | --- |
| `POST /api/session` | 学号或工号及密码认证成功后签发 Cookie。按 `activationState` 决定下一页，受限响应仅含阶段、首次改密标记及过期时间，普通会话返回当前成员与有效课程。 | 认证失败统一返回 401，不区分账号是否存在或停用。 |
| `GET /api/session` | 刷新后重新确认会话，按同一受限规则返回。 | 过期或撤销返回 401，清空上一个人的数据。 |
| `PUT /api/me/password` | 首次返回待绑会话，日常改密返回普通会话，替换 Cookie。 | 当前密码不符返回 403，新密码不合规则返回 422，失败不解除限制。 |
| `DELETE /api/session` | 服务端撤销当前会话并清除 Cookie，重复退出仍返回 204。 | 旧会话访问受保护资源返回 401。前端退出时清空页面、内存缓存与用户数据，返回或刷新不能恢复前一人的信息。 |

前端恢复普通会话后才加载作业列表，受限时根据激活阶段展示改密或验邮表单。退出和换号时取消未完成请求，依据会话代次丢弃旧响应及其错误。请求封装统一解析 code、message、details。400 仅保留非敏感输入，401 引导登录，403/404 清除无权查看的旧数据，409 刷新服务端状态并提示用户确认。上传使用 multipart/form-data 的 file 字段。超时重试同一操作时复用原请求键，换文件必须换键。对 int64 ID 使用无损解析，禁止转换成可能丢失精度的普通数字。

<a id="component-02"></a>

### 1.5 课程与作业授权

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | accountID、resourceID:ID，action:string |
| 输出（out） | memberID、assignmentID、获准动作；拒绝时不返回资源 |
| 操作与协作顺序 | ResolveResource → LoadMembership → CheckGrant |
| 核心数据 | Grant{memberID ID, assignmentID ID, action string, revokedAt Instant?} |
| 内部操作 | `Authorize(accountID, action, resourceID) → Decision` |
| 处理活动 | 按资源反查课程和作业，先验证成员有效，再检查角色、本人关系和单项授权。撤权与操作日志共同提交，写请求提交前复核。 |
| 边界验证 | 同一助教可答疑但未获补派权时，补派请求不得产生记录。 |

后端 `internal/access` | 前端 `web/src/features/access`

**接口**　内部授权服务，供所有业务入口调用。

**入口。** Authorize(ctx, accountID, action, resourceID) 由服务端按资源反查作业和课程。返回包含 memberID、assignmentID、action 的授权上下文。无会话返回 401，已登录但无权执行动作返回 403，资源存在性需要保密时按契约返回 404。默认拒绝未登记的动作。

| 操作 | 权限依据 | 代码检查位置 |
| --- | --- | --- |
| 发布与更正 | 有效教师成员及作业管理权限 | 锁定作业后核对 course_members.can_manage_assignments。 |
| 成员列表、录入与移除 | 普通会话且为本课有效教师 | 路径中的课程与成员必须一致。成员维护不继承作业管理或答疑权限，移除只针对本课学生。 |
| 重置临时密码 | 本课有效教师与本课未激活且无已验证邮箱的有效学生 | 锁内重查双方成员关系和目标账号，绑定先提交则拒绝重置，重置先提交则旧验证不能生效。 |
| 本人改密与邮箱 | 从会话取账号，按激活阶段和用途核验当前密码 | 锁后复核身份、阶段、验证用途和时效。找回只接受登记邮箱的专用验证码，不能用于激活。 |
| 答疑 | 本作业 assignment_qa_staff | 写答复前重查，不能从其他作业继承。 |
| 交稿、换稿、看回执 | 有效学生且为目标提交的作者 | 从会话确定作者，忽略客户端传入的身份。 |
| 互评配置、补派和迟交裁决 | 任课教师或具备 review_manage 的助教 | 不推导出身份查询权。 |
| 身份查询、查修订、读私有讨论 | 分别判断 identity_read、revision_read、discussion_read | 教师与助教按契约逐项判定，私有讨论单独授权。 |
| 读取匿名作品、写评语 | 当前任务属于该成员，且所请求版本是席位绑定的封存稿 | 在查详情、下载和写入三个入口重复检查。 |

**答疑授权维护。** M1-004 由教师在个人中心选择本课作业和助教，授予或撤销该作业的答疑权限。页面使用 `GET/PUT /api/courses/{courseId}/qa-grants`。后端验证普通会话、本课有效教师及作业管理权限，并确认作业和助教属于本课。权限继续以 `assignment_qa_staff` 为唯一来源。实际变更与 `assignment_qa_grant_audit` 同事务提交，记录教师、助教、作业、动作和时间。重试同一状态不重复写审计。答复写入事务调用 `AuthorizeAnswerWrite`，按问题反查作业并锁定当前授权，新请求即时受到已提交的撤权约束。能力扩展另行评审。

<a id="component-03"></a>

### 1.6 作业管理

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | assignmentID、基准版本号、标题、正文、截止时间、格式及评价维度列表 |
| 输出（out） | 要求版本 ID、版本号、发布时间和当前规则 |
| 操作与协作顺序 | SaveDraft → ValidateRules → Publish 或 Revise |
| 核心数据 | Requirement{assignmentID ID, version int, dueAt Instant, criteria []Criterion, formats []string} |
| 内部操作 | `CurrentRules(assignmentID) → Requirement` |
| 处理活动 | 教师保存草稿，发布时检查必填项、时间、格式和维度，再写入版本并切换当前引用。更正时锁定作业，比较客户端基准，保留旧版和历史回执。 |
| 边界验证 | 两个页面基于同一版本更正，后提交者先刷新，不允许静默覆盖。 |

后端 `internal/assignment` | 前端 `web/src/features/assignment`

**接口**　`listCourseAssignments`、`createAssignmentDraft`、`getAssignment`、`saveAssignmentDraft`、`publishAssignment`、`listAssignmentRevisions`、`reviseAssignment`

**页面与命令。** 列表按课程查询，学生只见已发布作业。编辑页把创建、保存、发布拆成独立操作。接口接收 title、description、format、deadline、timezone、criteria。草稿保存按契约提交完整字段结构，发布时再检查内容。更正提交 baseVersion、summary 和变动字段，版本过期返回 409，页面保留输入并显示最新版本供人工合并。

**草稿并发控制。** `draft_content` 中的 `draftVersion` 从 1 开始，旧草稿未记录时按 1 读取。保存和发布都在锁定作业并确认管理权限后核对请求头 `X-Draft-Version`。缺失或非法返回 400，版本不符返回 409 和 `DRAFT_CONFLICT`。保存成功后草稿版本加一。冲突时页面保留输入、展示最新内容，教师重新核对后才可再次保存或发布。

**数据约束。** 作业行保存草稿或当前要求引用。一个版本对应独立的允许格式和评价维度列表。版本号在同一作业内唯一。首次发布时在同一事务建立问答区并登记可答疑的任课教师。详情的 `publishedAt` 和 `publishedByMemberId` 取 V1，`updatedAt` 取当前版本的发布时间。更正后页面同时显示首次发布和最近更新时间。教师可按版本倒序查看历史，每版保留各自的发布人和时间。

**发布与更正**　草稿允许缺项，发布时一次检查标题、正文、时区、未来截止时间、格式、字节上限和评价维度。锁定作业行，确认教师权限与草稿状态，写 V1 及其格式和维度，再切换当前要求引用。更正时追加 V2，保存发布者、时间和更正摘要。已被互评轮次引用的维度不得覆盖。发布失败保留草稿，前端逐字段显示原因。

<a id="component-04"></a>

### 1.7 作业问答

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 作业或问题 ID、正文、identityMode（real / anonymous）、公开范围与指定成员列表 |
| 输出（out） | 问题 ID、当前答复版本及访问者可见的内容 |
| 操作与协作顺序 | CreateQuestion → PublishAnswer → VisibleAnswers |
| 核心数据 | Question{assignmentID ID, authorID ID, anonymous bool, public bool}；Answer{questionID ID, audience []ID} |
| 内部操作 | `VisibleAnswers(actor, assignmentID) → []AnswerView` |
| 处理活动 | 提问时分别保存匿名选择和问题公开范围。发布答复前验证管理权限和名单归属。列表、详情与直链共用答复可见性判定，再过滤提问人身份。 |
| 边界验证 | 问题公开但答复限指定成员时，未获准学生无法通过直链读取答复。 |

后端 `internal/qa` | 前端 `web/src/features/questions`

**接口**　`listQuestions`、`createQuestion`、`updateQuestionVisibility`、`publishAnswer`、`listVisibleAnswers`、`getAnswer`

**写入。** 学生提交 content 和 identityMode。real 与 anonymous 只控制姓名展示，scope 默认为 asker_teachers。提问者可以在开放期切换 class 或撤销公开。写前检查 open 和 closes_at，空白正文或过期请求不得创建问题。

**版本与授权。** 教学人员提交 content、unified 和 visibility。锁问题行，取消原答复的当前标记，追加新答复及名单。以 question_id 上的条件唯一索引保证只有一条当前答复。名单写入失败时原答复继续生效。普通答复只对提问者和获授权教学人员可见。撤销问题公开不能自动更改统一答复的授权范围。

**读取。** 学生问题列表展示本人问题及允许全班阅读的问题。统一答复列表过滤不可见内容后再分页和计数。答复详情使用同一判断，切换角色或撤销授权后清空本地缓存。

| 操作 | 允许条件 | 拒绝时必须保持 |
| --- | --- | --- |
| 修改问题公开范围 | 当前用户为提问者且满足问答规则 | 不修改原范围，不扩大已有答复的授权。 |
| 发布指定范围答复 | 教学人员有本作业权限，名单属于本课程 | 整个事务回滚，旧答复仍有效。 |
| 读取答复 | 在授权范围内或满足教学管理权限 | 不返回正文、成员名单及身份信息。 |

<a id="component-05"></a>

### 1.8 私有文件存储

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 文件流、允许类型、字节上限；读取时传作品版本 ID |
| 输出（out） | 不可变存储键、格式、实际字节数及摘要；授权读取返回文件流 |
| 操作与协作顺序 | Stage → Promote → Open；失败时 Discard |
| 核心数据 | StoredFile{key string, bytes int64, digest string, mediaType string} |
| 内部操作 | `Stage(stream, limits) → StoredFile` |
| 处理活动 | 按上限流式读取并校验内容，完成后才返回私有键。下载由版本反查授权，匿名访问使用安全下载名。清理前复查引用和未决写入。 |
| 边界验证 | 上传中断不生成可用引用；换稿后仍可按权限读取历史版本。 |

后端 `internal/storage` | 前端 `web/src/features/files`

**接口**　`readAuthorizedWorkFile`

**内部接口。** Stage(ctx, stream, limits) 返回临时键、实际字节数、格式和摘要。Promote(ctx, tempKey) 返回不可变存储键。Open(ctx, key) 返回只读流。Discard(ctx, tempKey) 清除未入库文件。业务构件持有版本 ID，只有存储适配器解析实际路径。

1. 为 API 容器挂载独立作品卷，按随机键分目录。上传流边读边限长，核对允许扩展名和实际格式，不使用原文件名拼路径。超过上限返回 413，类型不支持返回 415。Web 层的上传上限须覆盖业务允许的最大请求和表单开销。
2. 临时文件与目标文件使用同一卷。校验完成后原子移动到不可变键，再由提交或修订构件写 work_versions.storage_key。数据库回滚后仅清理可确认无引用的对象。进程重启后扫描超出保留期的孤立文件，先核对引用，禁止误删正在写入的文件。
3. 下载按 versionId 反查提交、作业和权限。支持作者读取本人版本，限评阅人读取本人任务封存稿，允许教学人员查阅正式修订稿。学生下载他人作品统一使用匿名文件名，响应设置 Cache-Control: private,no-store。
4. 文件丢失时返回不可读错误并记录请求号及版本号，不能返回空内容作为成功结果。上传页提示去除正文、文件属性中的身份信息，系统生成的匿名文件名不能消除正文署名。

<a id="component-06"></a>

### 1.9 提交与封存

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 作业 ID、提交 ID（首交为空）、文件引用、请求键、服务端时间 |
| 输出（out） | 回执编号、版本号、接收时间、摘要；封存返回有效版本清单 |
| 操作与协作顺序 | Submit 或 Replace → MyReceipt；到期调用 Seal |
| 核心数据 | Submission{currentID ID?, sealedID ID?}；Receipt{versionID ID, receivedAt Instant, digest string} |
| 内部操作 | `Seal(assignmentID) → []SealedWork` |
| 处理活动 | 对同一作业串行复核提交和封存。先处理已完成的幂等重放，再按服务端时间决定新写入。封存仅锁定最后一次成功的版本，未交者不生成空稿。 |
| 边界验证 | 换稿上传跨越截止时刻，新写入失败，封存和回执仍指向旧稿。 |

后端 `internal/submission` | 前端 `web/src/features/submissions`

**接口**　`submitWork`、`replaceWorkVersion`、`listSubmissionVersions`、`getMySubmissionReceipt`

提交页显示当前稿、历史版本和回执，只有服务端返回成功回执后才显示“已提交”。断网后先查询本人回执，不根据浏览器上传进度判断成功。封存扫描与发布前复核共用 Seal 方法。

提交记录以作业和作者为唯一组合。每次成功交稿生成独立作品版本与回执，当前版本和封存版本都必须属于同一提交记录。对应 UC-04 至 UC-06、NFC-03。

| 入口 | 内部方法 | 条件与返回 |
| --- | --- | --- |
| POST /api/assignments/{assignmentId}/submissions | Submit | 首次有效提交，返回 V1 回执。已有成功提交时提示走换稿接口。 |
| POST /api/submissions/{submissionId}/versions | Replace | 本人、允许换稿、未截止。生成新版本和新回执。 |
| GET /api/assignments/{assignmentId}/submissions/me | MyReceipt | 只查询本人。显示提交状态、当前版本和封存后的实际评阅版本。 |
| 定时扫描到期作业，发布前再次检查 | Seal | 锁定有效版本并返回封存稿清单。已封存则返回同一结果。 |

```go
type SubmissionService interface {
    Submit(context.Context, Actor, SubmitCommand) (Receipt, error)
    Replace(context.Context, Actor, ReplaceCommand) (Receipt, error)
    MyReceipt(context.Context, Actor, int64) (SubmissionView, error)
    Seal(context.Context, int64) ([]SealedWork, error)
}
```

SubmitCommand 包含作业 ID、请求键与已校验的文件引用。ReplaceCommand 使用提交记录 ID 定位作业。Receipt 包含提交编号、文件名、版本、保存时间和状态。SealedWork 仅在内部传递提交记录、作者成员编号与封存版本编号，禁止直接序列化给评阅人。

#### 1.9.1 写入算法

![交稿、重放与截止复核活动图](activities/submission.png)

图中以通过入口校验的上传请求为起点。封存由截止调度或发布前复核触发，交稿请求在返回回执后结束，不等待截止。

1. 从会话取成员身份，预查作业配置。限制上传字节数，校验格式，流式计算摘要。原文件名只做元数据，实际文件以随机存储键写入私有区域。
2. 确认文件可读后开启事务。先锁作业记录，再按提交记录编号加锁。首交通过作业与作者的唯一约束避免并发插入两份提交记录。上传期间不持有数据库锁。
3. 复核身份与幂等键。已成功的同参请求返回原回执。新操作按最新要求重新检查文件、允许换稿标志、封存状态和截止时间，不能沿用上传开始时间。
4. 在锁内计算下一版本号，写入 work_versions，更新 submission_records.current_version_id，增加 submission_receipts。保存时再次用数据库实时时钟检查截止，等于截止即拒绝。任一步失败均回滚。
5. 提交成功后返回回执。若响应丢失，客户端用原请求键查询或重放。数据库提交结果不明时先查幂等记录，不能直接删除文件。定期清理过期且无数据库引用的孤立文件。

#### 1.9.2 状态与并发

| 起始状态 | 事件 | 最终状态与不变量 |
| --- | --- | --- |
| 未提交 | 文件无效或写入失败 | 无回执、无有效版本。 |
| 已提交 V1 | 成功换稿 | 当前稿为 V2，V1 与旧回执仍可查。 |
| 已提交 V1 | 换稿与封存竞争 | 若 V2 在截止前成功保存则封存 V2，否则仍封存 V1。 |
| 已封存 | 再次扫描、重复请求或新换稿 | 仅同参成功请求可重放旧结果，新换稿不生效，封存引用不变。 |

Seal 与交稿采用同一加锁顺序。到期后按记录 ID 升序读取有效提交，只写入尚未设置的 sealed_version_id。缺交者不生成空作品。封存完成标记与整批引用一起提交。任务发布只读封存清单，修订稿另存，不更新交稿回执。

<a id="component-07"></a>

### 1.10 互评分配

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 冻结要求版本、有效提交者列表、每稿人数 k、评阅截止及反馈发布时间 |
| 输出（out） | 检查返回人数上限；发布返回轮次、席位数和任务数 |
| 操作与协作顺序 | Check → Publish → CheckTask；变更席位用 ReplaceTask 或 ConfirmResult |
| 核心数据 | Round{ruleID ID, count int, dueAt Instant}；Slot{taskID ID, effectiveFeedbackID ID?} |
| 内部操作 | `Publish(command PublishCommand) → RoundView` |
| 处理活动 | 在发布事务内重读规则和封存清单，重新计算人数上限，再批量写入席位和任务。只有全部校验通过才公开本轮。 |
| 边界验证 | 人数检查后成员被移除时重新检查资格，不能沿用旧名单。 |

后端 `internal/review/allocation` | 前端 `web/src/features/allocation`

**接口**　`checkReviewCount`、`publishReviewRound`

检查接口接收 targetPerWork、reviewDueAt、feedbackReleaseAt、discussionCloseAt。将配置与已封存名单一起校验，返回合格人数、上限和 valid。校验失败时只显示原因，不创建任务。配置页变更人数后清除旧结果，发布接口必须再检查一次。

轮次固定要求版本，席位关联封存版本，任务记录实际评阅人。补派可以增加任务历史，同一席位最多保留一个有效结果。对应 UC-10 至 UC-17、NFC-01 至 NFC-03。

```go
type AllocationService interface {
    Check(context.Context, Actor, ReviewConfig) (CheckResult, error)
    Publish(context.Context, Actor, PublishCommand) (RoundView, error)
}
```

| 请求 | 输入和职责 |
| --- | --- |
| PUT /api/assignments/{assignmentId}/review-check | 教师或获授权助教提交每稿人数与期限。返回合格人数、上限和 valid。人数不足仍返回校验结果，不创建任务。 |
| POST /api/assignments/{assignmentId}/review-publication | 根据最新封存清单重新校验并发布。检查与正式写入必须在同一事务内完成。 |

#### 1.10.1 分配算法

![互评发布活动图](activities/allocation.png)

**席位操作契约**　以下操作由互评组织实现，补派、迟交和反馈服务不得绕过它直接修改席位。调用方传入同一事务，期望值必须来自刚刚核对的目标席位。

| 操作 | 前置条件 | 后置条件 |
| --- | --- | --- |
| `CheckTask(taskID, actor) → TaskContext` | 评阅人属于本轮，任务与席位、封存稿关系一致 | 返回任务状态、冻结维度和可执行动作。被替换任务不能作为当前任务提交 |
| `ReplaceTask(slotID, expectedTaskID, candidateID, deadline) → TaskID` | 当前任务匹配、已到期、无有效结果、替补有资格 | 原任务标为被替换，新增任务并更新当前引用，原席位编号不变 |
| `ConfirmResult(slotID, taskID, feedbackID, expectedID?) → Result` | 意见属于该席位的任务，实际有效引用匹配预期，正常提交或获准裁决 | 保存唯一有效引用。结果数量按有有效引用的席位统计，不随同一任务的评语条数增加 |

首版按每位有效提交者一份封存稿且均可互评设计。设有效人数为 n，每稿需要 k 位评阅人。仅当 1 ≤ k < n 时可以按以下方式分配。若后续增加回避关系，须重新验证候选集合，不能直接使用人数上限保证可分配。

```text
在事务内锁定作业与轮次，读取并核对最新封存清单
若同一轮已发布，返回已发布的同一结果（200），不再创建任务
将合格成员洗牌一次，得到数组 P，测试使用固定排列
对每个位置 i（0 至 n−1），从 1 到 k 遍历偏移量 j
    取 P[i] 的封存稿，创建第 j 个席位
    指派 P[(i+j) mod n]，保存任务与席位关联
核验任务总数为 n*k，每稿无重复评阅人、无自评
保存发布状态与幂等结果，整体提交
```

例如顺序为 A、B、C、D 且 k=2，A 的作品由 B、C 评阅，B 由 C、D 评阅，C 由 D、A 评阅，D 由 A、B 评阅。每名成员收到两项任务。若生成第七项时写入失败，整轮回滚，学生看不到残缺的任务列表。

<a id="component-08"></a>

### 1.11 匿名访问

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 当前成员 ID、任务 ID、封存版本 ID |
| 输出（out） | 本人任务、截止时间、冻结维度及匿名文件引用 |
| 操作与协作顺序 | CheckTask → LoadSealedVersion → ProjectAnonymous |
| 核心数据 | TaskView{taskID ID, dueAt Instant, criteria []Criterion, fileRef string} |
| 内部操作 | `AnonymousTask(actor, taskID) → TaskView` |
| 处理活动 | 核验当前任务归属和状态，由席位读取封存版本。仅复制允许字段，文件入口再次鉴权；不向浏览器返回作者标识、存储键或原文件名。 |
| 边界验证 | 其他评阅人替换任务号，列表、详情和文件下载均不得泄露作品。 |

后端 `internal/review/access` | 前端 `web/src/features/review-tasks`

**接口**　`listMyReviewTasks`、`getMyReviewTask`

**读取路径。** listMyReviewTasks 以当前成员过滤，返回任务号、匿名作品标识、状态和截止时间。getMyReviewTask 根据 taskId 反查 slotId 和 sealedVersionId。任务列表、直链、文件下载均调用同一资源校验。任务被替换后不再授予新的作品访问权，已公开历史讨论按原契约另行判断。

**输出约束。** 使用面向评阅人的专用响应结构，禁止直接返回数据库实体。匿名标识在同一任务上下文内稳定，不能反推出账号。页面、响应、缓存、下载名和错误信息均不得含对方姓名、学号、邮箱、成员编号及存储路径。

<a id="component-09"></a>

### 1.12 评阅反馈

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 任务 ID、评价维度 ID、非空正文、范围和可选原文位置 |
| 输出（out） | 意见 ID、所属任务、发布状态与原文摘录 |
| 操作与协作顺序 | CheckTask → ValidateLocation → RecordFeedback → ConfirmResult |
| 核心数据 | Opinion{taskID ID, criterionID ID, body string, location Location?} |
| 内部操作 | `RecordFeedback(command) → FeedbackView` |
| 处理活动 | 锁定任务并校验所属维度和封存稿坐标。正常意见落库后调用席位确认操作；已被替换的任务交迟交分支。意见发布前不出现在作者列表。 |
| 边界验证 | 同任务下两条不同维度的意见保存两条，席位只计一份。 |

后端 `internal/review/feedback` | 前端 `web/src/features/feedback`

**接口**　`submitReviewFeedback`、`listAuthorFeedback`、`getFeedback`

评阅编辑器按轮次冻结的维度渲染，提交 criterionId、body、scope 和必要的位置数据。正文为空、维度跨版本或坐标超出原文一律拒绝，保留已填写字段。作者端只读取已发布意见，按维度和封存稿位置排序。

1. **提交意见。** 按轮次、席位、任务顺序加锁。校验评阅人、截止时间、维度归属、非空正文和定位范围。整篇意见不写局部坐标。局部意见必须能在封存稿定位，保留原文摘录。失败不清空前端已输入字段。
2. **计算有效数。** 调用任务管理的 ConfirmResult 将首条有效意见关联到席位，任务转 completed。后续同任务意见独立保存，按任务归组展示，不重复占用席位。重复请求只返回原成功结果。发布器与写操作共用锁顺序。达到 feedbackReleaseAt 后释放符合条件的意见，重复扫描只处理未发布记录。

作者使用 listAuthorFeedback 获取按维度组织的已发布意见，getFeedback 返回原定位及摘录。位置无效时保留摘录和提示，不能改用修订稿。

<a id="component-10"></a>

### 1.13 评语讨论

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 评语 ID、当前成员 ID、非空消息正文 |
| 输出（out） | 消息 ID、对话角色、正文与时间，按时间和编号排序 |
| 操作与协作顺序 | LoadFeedback → CheckParticipant → AppendMessage |
| 核心数据 | Message{feedbackID ID, senderID ID, body string, createdAt Instant} |
| 内部操作 | `AppendMessage(feedbackID, body) → MessageView` |
| 处理活动 | 由原评语查作品作者和原评阅人，检查可见状态及发送资格，写入非空消息。按时间和消息号排序，向另一方只显示对话角色。 |
| 边界验证 | 另一席位的评阅人及后续替补不能继承原讨论的读写权。 |

后端 `internal/review/discussion` | 前端 `web/src/features/discussion`

**接口**　`listFeedbackMessages`、`postFeedbackMessage`

**接口与权限。** listFeedbackMessages 先验证反馈已发布且当前人属于讨论。作者可发送 question，对应有效任务的评阅人只能 reply 同一串中已存在的追问。获独立授权的教学人员可读不可代答，其他评阅人不能读写。

**事务与界面。** postFeedbackMessage 从会话推导发件人，锁定关联任务并复核当前权限、消息类型、目标追问和 discussionCloseAt。保存时间必须早于关闭时间。写入 review_discussion_messages 后按发送时间和编号排序返回。已关闭讨论可按权限阅读，发送失败保留输入，不将失败消息显示为已送达。

<a id="component-11"></a>

### 1.14 身份审计

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 操作者 ID、作业 ID、目标任务或封存版本 ID |
| 输出（out） | 获准的身份字段；持久化审计记录 |
| 操作与协作顺序 | Authorize → ResolveIdentity → AppendAudit → ReturnIdentity |
| 核心数据 | AuditEntry{actorID ID, targetID ID, action string, occurredAt Instant} |
| 内部操作 | `QueryIdentity(actor, target) → IdentityView` |
| 处理活动 | 核验实名查询授权和作业归属，读取必要身份字段，提交查询记录后才响应。实名结果不进入匿名视图缓存。 |
| 边界验证 | 审计写入失败时不返回实名，普通日志仅保留请求号和失败原因。 |

后端 `internal/review/audit` | 前端 `web/src/features/identity-audit`

**接口**　`queryReviewIdentity`

queryReviewIdentity 与匿名详情分离。教学人员从管理页选择目标，服务端核对 identity_read 与作业范围，按任务和封存稿反查真实关系。查到结果后先写 review_identity_audits，记录查询者、目标、时间，提交成功后才返回结果。

审计落库失败时请求失败且不返回真实身份。审计日志仅保存核查所需标识，通用请求日志不写入响应正文。身份结果不复用学生端缓存，离开管理页即清空。

<a id="component-12"></a>

### 1.15 漏评补派

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 席位 ID、预期任务 ID、补派截止时间、候选成员及其负载 |
| 输出（out） | 替补任务 ID、补派记录 ID、通知待办 ID |
| 操作与协作顺序 | ListMissing → SelectCandidate → ReplaceTask → Enqueue |
| 核心数据 | Replacement{slotID ID, oldTaskID ID, newTaskID ID, deadline Instant} |
| 内部操作 | `Reassign(command) → TaskView` |
| 处理活动 | 按席位锁重算缺额，排除作者和已评同稿人员，选择合格替补。调用任务管理替换当前任务，同时保存补派历史和待办。 |
| 边界验证 | 并发补派只有一次成功，无候选时保持原席位并返回可解释原因。 |

后端 `internal/review/reassignment` | 前端 `web/src/features/missing-reviews`

**接口**　`listMissingReviews`、`reassignReviewSlot`、`listReassignments`

管理页按作品展示目标份数、有效席位数、到期未完成数及补派历史。提交 expectedTaskId 与 replacementDueAt。候选人按现有负载从低到高选择，同负载用稳定规则排序。请求失败保留原列表，发生 409 时先刷新状态再决定是否重新提交。

入口为 `POST /api/review-slots/{slotId}/reassignments`，内部方法为 `Reassign(context.Context, Actor, ReassignCommand) (TaskView, error)`。

席位表示需要的一份评阅，任务表示一次指派，意见表示评阅内容。三个数量不能混用。按轮次、封存稿、席位序号唯一约束席位。同一席位至多一个有效结果，同一任务可以有多条意见。

1. 漏评查询只计已到期且没有有效结果的席位。操作者必须具备本作业的互评管理权限。
2. 按轮次、席位、任务的顺序加锁。复核当前任务是否等于 expectedTaskId、原任务是否到期、是否已有结果。若另一人已经补派，返回 409，前端刷新清单。
3. 排除作者、原评阅人和本稿已有的评阅人。无合格替补返回 409 NO_REPLACEMENT_CANDIDATE，保留原状态。新期限须晚于当前时间。
4. 同一事务内把原任务标为 replaced，插入替补任务、补派记录、通知待办和幂等结果。提交后投递器领取待办，发送失败保存原因，重试复用原待办。

<a id="component-13"></a>

### 1.16 迟交处理

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 迟交意见 ID、预期有效意见 ID（可空）、采纳或舍弃决定 |
| 输出（out） | 裁决状态、有效意见 ID 和操作时间 |
| 操作与协作顺序 | LockSlot → CompareResult → DecideLate → SaveDecision |
| 核心数据 | Decision{feedbackID ID, expectedEffectiveID ID?, choice string, operatorID ID} |
| 内部操作 | `DecideLate(command) → DecisionView` |
| 处理活动 | 只处理待裁决意见，在同一席位锁下比较预期与实际结果。舍弃只记决定；采纳须通过业务规则并由任务管理更新唯一有效引用。 |
| 边界验证 | 替补先完成时旧决定冲突，未批准的覆盖规则不得执行。 |

后端 `internal/review/late` | 前端 `web/src/features/late-feedback`

**接口**　`listLateFeedback`、`decideLateFeedback`

**队列与并发。** listLateFeedback 只返回有权管理的作业。原任务已被替换时，提交的意见进入 late_pending，不恢复原任务。管理页同时显示待处理意见和当前有效结果。decideLateFeedback 携带 decision 与 expectedEffectiveFeedbackId。若替补已提交导致结果变化，返回 409，让操作者重新核对。

| 当前状态 | 操作 | 持久化结果 |
| --- | --- | --- |
| late_pending | 舍弃 | 转 late_discarded，记录操作人、时间，不改变有效结果。 |
| late_pending | 经授权采纳 | 转 late_accepted，原子更新唯一结果，按发布时间决定是否立即对作者可见。 |
| 已裁决 | 重复或相反决定 | 同键同参重放原结果，冲突请求拒绝，不再次改变计数。 |

被替换者迟交时保存 late_pending，不自动计数。有效评阅到达时在同一席位锁下选定唯一结果。已存在替补结果时是否允许改采迟交，沿用概要设计待决项，规则批准前不得自动覆盖。

![补派及后续迟交裁决活动图](activities/replacement.png)

补派与迟交是两次独立请求。图中下半段仅在原评阅人随后交评时发生。补派成功后立即释放锁，不等待原评阅人或邮件响应。

```text
收到迟交决定时
    开启事务并按轮次、席位、任务顺序加锁
    复核操作者权限和原意见所属席位
    同键同参已完成则重放，否则要求意见仍待裁决
    有效引用与预期不同则回滚，返回冲突
    若舍弃，写入处置记录，保持当前有效引用
    若采纳，先校验覆盖规则，再调用 ConfirmResult
    任一步失败则回滚，否则共同提交决定和席位结果
```

**迟交裁决**　按现有契约，管理端提交 expectedEffectiveFeedbackId。服务端锁席位并比较当前结果。若已变化则拒绝并刷新。仅允许处置 late_pending。舍弃时记录决定和操作者。采纳时在同一事务内切换有效结果，并保留旧意见、原讨论和修订回应。旧公开意见标注 isEffective=false，新结果到达发布时间后才对作者可见。这项规则需在正式评审时确认。

<a id="component-14"></a>

### 1.17 邮件通知

<a id="identity-mail"></a>

#### 1.17.1 M1 邮箱验证

发码服务由身份构件调用，邮件适配器只接收收件地址、一次性内容、到期时间和幂等键。验证码不进入补派通知队列。以服务端 UTC 时间判断有效期。

| 入口 | 发码前提和收件人 | 确认与结果 |
| --- | --- | --- |
| 激活 `activate` | 待绑会话，核对当前密码，发送至申请地址 | 按请求编号、目标和验证码确认，写入已验证地址与时间，激活并签发普通会话 |
| 改密 `change_password` | 普通会话，核对当前密码，只发至登记邮箱 | 在改密接口提交原密码、新密码、请求编号与验证码 |
| 换绑 `change_email` | 核验当前密码，新地址与原址不同。同一 `group_id` 下为 `change_old` 和 `change_new` 分别发码 | 以新址请求编号定位同组两条记录，核对 `oldCode` 和 `code`。两者均通过才替换邮箱，轮换会话 |
| 找回 `recover` | 输入登录名。服务端仅为启用且已激活的账号向登记地址发码 | 按登录名定位最新找回请求。过期、错码和无可用请求均不给出账号资料。成功重置后不自动登录 |

**登录页交互**　忘记密码页固定展示登录名、验证码和新密码输入框。对格式正确的申请统一返回 202 及相同提示，不返回邮箱、账户状态或实名。后台按登录名与来源限频，不因投递结果改变公开响应。

1. **申请**　核验用途与会话，按账号、收件目标和来源限频。拒绝重发时保留原请求和输入框。允许重发后在事务内作废同用途旧组，写入新组、验证码摘要及到期时间，提交后才调用邮件服务。不同用途不可互相确认。
2. **投递**　仅对仍为最新且有效的记录写入 `accepted_at`。换绑必须两封均受理，部分失败则整组失效。登录态发码成功返回 202，受理回执到达时请求已失效则返回 409，投递失败提示重试。找回入口始终遵循统一受理响应。
3. **确认**　依次锁定账号、按编号排序的同组记录。取得全部锁后读取实际时钟，复核会话、资格、用途、账号、地址、最新组、受理和消费状态。仅允许 `now < expires_at`。错码需单独提交计数，达到上限使整组失效。
4. **提交**　同一事务内消费本组、写入凭据或邮箱、撤销旧会话及其余在途验证码，按用途决定是否签发新会话。提交失败不得部分生效。并发确认只能成功一次。

#### 1.17.2 M3 补派提醒

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 待办 ID、收件地址、模板参数、请求键、租约到期时间 |
| 输出（out） | 供应商消息 ID、受理状态、尝试次数、下次重试时间或错误类别 |
| 操作与协作顺序 | Claim → Send → RecordResult；失败时按类别重试 |
| 核心数据 | Delivery{reassignmentID ID, attempts int, leaseUntil Instant?, providerID string?} |
| 内部操作 | `DeliverDue(now, limit) → DeliveryReport` |
| 处理活动 | 按到期顺序领取待办，提交租约后再发信。回写时匹配本次租约，重复发送使用同一请求键和内容。区分已受理、可重试、终止及结果未知。 |
| 边界验证 | 旧线程在新线程成功后恢复，不能覆盖成功结果或再次派单。 |

后端 `internal/notification` | 前端 `web/src/features/notification-status`

**接口**　`getNotificationDelivery`、`retryNotificationDelivery`

管理页只通过 getNotificationDelivery 和 retryNotificationDelivery 操作投递待办。接口按补派编号查询，返回状态、尝试次数和脱敏错误。重试入口检查互评管理权限，不能通过输入其他收件地址转发邮件。

补派事务提交后才允许发送。浏览器只访问研改后端，不能获得服务密钥。通过 Go 的 net/http 实现 ResendSender，业务层依赖以下接口，测试时替换为本地模拟实现。

```go
type MailSender interface {
    Send(ctx context.Context, key string, msg Reminder) (providerID string, err error)
}
```

| 配置或请求项 | 约定 |
| --- | --- |
| RESEND_API_KEY | 由运行环境注入，仅在服务端构造 Authorization: Bearer 头。日志、前端构建和仓库不保存真实值。 |
| RESEND_FROM、APP_BASE_URL | 使用已验证的发件地址和收件人可访问的站内地址。收件人在其他设备操作时不得把 localhost 写进邮件。 |
| 请求 | POST https://api.resend.com/emails，Content-Type 为 application/json。Idempotency-Key 使用 review-reassignment/{reassignmentId}，同一待办重复发送时保持请求内容一致。 |
| 正文 | from 为配置地址，to 只含替补收件地址，subject 为“研改 - 新的评阅任务”，text 只含期限及登录入口。不得附作品、评语、真实作者或免登录下载链接。 |
| 成功 | 取得响应 id 后记录供应商消息编号。sent 表示 Resend 已接受请求，不能据此断言邮件已送达收件箱。 |

**状态流转与恢复**

1. 补派事务以 reassignment_id 为主键写入 review_notification_deliveries，初始 pending。实现前在迁移中补充 provider_message_id、first_attempt_at 和可复用的投递参数快照，限制读取权限。待办缺少有效配置时记录配置错误，不影响站内任务。
2. 工作线程短事务认领到期记录，使用 FOR UPDATE SKIP LOCKED，转 sending，递增 attempt_count，设置 lease_until 后提交。网络请求在事务外发出。建议超时 10 秒、租约 60 秒。回写时校验认领的 attempt_count，防止旧线程覆盖新结果。
3. 成功后置 sent，清除租约和错误。连接超时、限流、服务端错误进入 failed，建议按 1、5、30 分钟延迟重试，遇到限流遵守服务端重试提示。地址、鉴权或参数错误不自动循环。投递器异常退出时由下一轮扫描回收过期租约。
4. 管理端读取状态、次数和脱敏错误。人工重试返回 202，仅重排同一条失败待办。已发送或仍在有效租约内的请求不能重复领取。超过首次尝试 24 小时且投递结果未知时，停止自动重发并先核对供应商记录，避免幂等键过期后重复通知。

重试间隔和租约长度由服务端配置。调整参数时应同时核对请求超时、租约回收和幂等窗口，避免同一待办被并发投递。

<a id="component-15"></a>

### 1.18 修订回应

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 修订草稿 ID、封存版本 ID、评语 ID、处理选择、理由及新定位或删除说明 |
| 输出（out） | 修订版本号、已保存回应和未回应评语 ID 列表 |
| 操作与协作顺序 | UploadDraft → SaveResponse → SubmitRevision |
| 核心数据 | Response{revisionID ID, feedbackID ID, choice string, reason string, location Location?} |
| 内部操作 | `SubmitRevision(revisionID) → RevisionView` |
| 处理活动 | 从同一提交取得封存稿与可回应意见。按修订版和评语保存回应。提交时复查作者、期限、回应完整性及文件引用，再冻结本版。 |
| 边界验证 | 第二版保存失败，第一版回应仍可查看，不把旧位置套到新文件。 |

后端 `internal/revision` | 前端 `web/src/features/revision-editor`

**接口**　`uploadRevisionDraft`、`saveRevisionResponse`、`submitRevision`

修订编辑器先加载封存稿和已公开意见，再选择或新建草稿。前端以修订版本 ID 和意见 ID 为组合键保存编辑状态。作者换文件后重新确认位置，不能直接把旧坐标复制到新版本。提交前列出未回应意见，按契约提示但不自动阻止提交。重复确认同一草稿返回原提交结果。

| 内部方法 | 校验与写入 | 返回给页面 |
| --- | --- | --- |
| UploadDraft | 作者本人、已封存、修订期开放。先校验文件再新增 work_versions 和 revision_versions，绑定 base_sealed_version_id。 | 201、草稿 ID 和文件元数据。换文件新建草稿，原回应不自动复制。 |
| SaveResponse | 锁定草稿，核对意见已发布且属于同一封存稿。按 revision_version_id + feedback_id 唯一键更新回应及定位。 | 200、当版回应。已提交版本不可修改，重复保存不增加条目。 |
| SubmitRevision | 锁提交记录及草稿，复核修订窗口、文件存在性、意见归属及位置。分配正式版本号，冻结文件和回应。 | 200、修订编号及 unansweredFeedbackIds。失败保留原有效修订稿。 |

回应采用 accepted、partial 或 not_adopted。所有回应必须有理由。采纳或部分采纳时校验位置在当前修订文件中，原段删除时记录删除说明，未采纳可仅写理由。定位从 1 开始，原评语的位置始终属于封存初稿。

<a id="component-16"></a>

### 1.19 版本对照

| 设计项 | 约定 |
| --- | --- |
| 输入（in） | 所选修订版本 ID、当前访问者；基准版本由服务端反查 |
| 输出（out） | 封存稿与修订稿引用、差异区段、两侧行号、该版回应 |
| 操作与协作顺序 | LoadRevision → LoadBase → CompareRevision → AttachResponses |
| 核心数据 | Comparison{baseID ID, revisionID ID, changes []Change, responses []Response} |
| 内部操作 | `CompareRevision(revisionID) → Comparison` |
| 处理活动 | 按所选修订版反查封存基准。文本按行生成增删序列并保留两侧行号，PDF 并排展示，其他格式提供授权文件及定位。切换版本重新加载对应回应。 |
| 边界验证 | 任一侧文件缺失返回不可用，不能用空文本生成全部删除或无变化结果。 |

后端 `internal/revision/comparison` | 前端 `web/src/features/comparison`

**接口**　`listRevisionVersions`、`getRevisionDetail`、`compareRevision`

**查询。** listRevisionVersions 对作者返回本人可见版本，对有权教学人员只返回已提交版本。getRevisionDetail 加载该版回应，原文定位取自封存稿。compareRevision 要求 baseVersionId 等于该提交的封存版本，拒绝跨作品组合。

**差异计算。** 读取双方不可变文件，文本统一换行符后按行计算增删变化，再将相邻的删除与插入合并显示为修改。分别保留两侧起止行号，定位坐标仍按原文件解释。PDF 返回双栏预览，其他格式提供授权文件和人工定位。文件读取失败返回 503，不能把失败解释为无变化。

| 内部方法 | 校验与写入 | 返回给页面 |
| --- | --- | --- |
| CompareRevision | 校验访问者权限、同一提交关系和基准版本。读取双方文件后计算差异。 | 文本返回增改删，PDF 并排，其他格式返回文件及定位。文件不可读返回 503。 |

**页面状态**　修订工作区以 revisionVersionId 区分缓存。切换版本时先取消上一请求或丢弃过期响应，再加载当前文件、回应和位置。保存失败保留编辑内容。教师与获授权助教仅读已提交版本，评阅人不得读取修订稿。私有讨论单独鉴权。最终采纳判断由教师作出，系统不因作者保留原方案自动判为失败。

#### 1.19.1 版本对照算法

1. 按修订版本查提交记录，核验访问权，再由同一提交反查封存版本。客户端不能单独指定另一份作品作为基准。
2. 检查两个对象均可读。对文本统一换行符，保留空行、缩进和行号。对两份行序列执行 Myers 差异算法，沿最短编辑路径合并连续的等同行、删除和插入。相邻删除与插入可并列展示，原坐标仍分别属于各自版本。
3. 以 `(revisionID, feedbackID)` 关联回应。原定位只在封存稿解释，新定位只在选定稿解释。删除段落显示删除说明，未采纳显示理由。不能用文本相似度自动判定是否采纳。
4. 文本超出配置的计算预算时提供两份原文并注明未生成自动差异。PDF 采用双栏阅读，其他文件保留授权下载。文件缺失与无差异是两种不同结果。

例如初稿三行为“目的、方法、结论”，修订稿为“目的、实验方法、结论、局限”。原第 2 行仍定位到“方法”，对应回应指向修订稿第 2 行，最后一行单独标为新增。切换到另一版后重新取该版回应。

### 1.20 跨构件操作示例

以四名学生每稿两评为例，甲的作品由乙和丙评阅。乙到期未评，丙已提交有效意见。助教发起补派时，页面传入乙所在席位和当前任务编号。调用顺序如下。

```text
Reassign(slotID, expectedTaskID, deadline)
    复核操作者在本作业的补派权限
    开启事务，锁定轮次、席位和当前任务
    若当前任务已改变、尚未到期或已有有效结果，回滚并返回冲突
    候选集 = 本轮合格成员 − 作者 − 已经承担过本稿评阅的成员
    若候选集为空，保留缺额并返回原因
    按当前负载升序、成员编号升序选择第一人
    新任务 = ReplaceTask(slotID, expectedTaskID, 候选人, deadline)
    保存补派记录和对应邮件待办
    若任一步失败则回滚，否则提交并返回新任务编号
```

本例只有丁符合条件。提交后仍为两个席位，只有丙的评阅有效。丁交评后有效数变成二。若乙此时迟交，意见进入待裁决状态，计数保持为二。若乙在补派事务取得锁之前已经完成有效评阅，助教的请求应返回冲突，不能再为丁创建任务。

### 1.21 接口与事务设计取舍

| 设计取舍 | 采用方案与原因 | 复核方式 |
| --- | --- | --- |
| 分配、补派各自改任务，或集中维护席位 | 集中维护。两个流程对同一席位的竞争必须共用一套有效性判定 | 并发提交补派和评阅，核对任务历史与有效数 |
| 数据库事务内发信，或提交后投递 | 先提交站内任务与待办。外部超时不会延长席位锁或导致重复补派 | 模拟响应丢失、租约接管和重复调用 |
| 保存整份对照结果，或按指定版本计算 | 以不可变文件和回应为依据按需生成，避免缓存串版。若耗时超过预算，再评估按两版摘要缓存 | 使用两份修订稿交替查看，并核对删除和保留理由 |

<a id="routes"></a>

### 1.22 HTTP 接口与构件对应表

按 OpenAPI 的 operationId 定位处理函数。本版共 55 项操作，其中 [M1 账号与课程成员](../04-high-level-design/api/identity.yaml)占 14 项。

| 所属构件 | 用途 | operationId | 方法与路径 |
| --- | --- | --- | --- |
| 身份认证 | 登录（UC-25） | `login` | `POST /api/session` |
| 身份认证 | 查询当前会话（UC-25） | `getSession` | `GET /api/session` |
| 身份认证 | 退出（UC-25） | `logout` | `DELETE /api/session` |
| 身份认证 | 查看个人中心（UC-27） | `getProfile` | `GET /api/me` |
| 身份认证 | 修改本人密码（UC-27） | `changePassword` | `PUT /api/me/password` |
| 身份认证 | 发送验证码（UC-27、28） | `requestEmailVerification` | `POST /api/me/email-verifications` |
| 身份认证 | 确认绑定或换绑（UC-28） | `confirmEmailVerification` | `POST /api/me/email-verifications/{verificationId}/confirm` |
| 身份认证 | 申请找回密码（UC-29） | `requestPasswordRecovery` | `POST /api/password-recovery` |
| 身份认证 | 确认重设密码（UC-29） | `confirmPasswordRecovery` | `POST /api/password-recovery/confirm` |
| 身份认证、课程与作业授权 | 查看课程成员（UC-24） | `listCourseMembers` | `GET /api/courses/{courseId}/members` |
| 身份认证、课程与作业授权 | 录入一名学生（UC-24） | `addCourseMember` | `POST /api/courses/{courseId}/members` |
| 身份认证、课程与作业授权 | 导入学生名单（UC-24） | `importCourseMembers` | `POST /api/courses/{courseId}/members/import` |
| 身份认证、课程与作业授权 | 移除课程成员（UC-24） | `removeCourseMember` | `DELETE /api/courses/{courseId}/members/{memberId}` |
| 身份认证、课程与作业授权 | 重置临时密码（UC-26） | `resetTemporaryPassword` | `POST /api/courses/{courseId}/members/{memberId}/temporary-password` |
| 作业管理 | 查看本班已发布作业列表（UC-03） | `listCourseAssignments` | `GET /api/courses/{courseId}/assignments` |
| 作业管理 | 创建作业草稿（UC-01 前置） | `createAssignmentDraft` | `POST /api/courses/{courseId}/assignments` |
| 作业管理 | 查看作业当前要求（UC-03） | `getAssignment` | `GET /api/assignments/{assignmentId}` |
| 作业管理 | 保存作业草稿（整体替换，UC-01 前置） | `saveAssignmentDraft` | `PUT /api/assignments/{assignmentId}` |
| 作业管理 | 发布作业（UC-01） | `publishAssignment` | `POST /api/assignments/{assignmentId}/publish` |
| 作业管理 | 查看要求版本历史（UC-02） | `listAssignmentRevisions` | `GET /api/assignments/{assignmentId}/revisions` |
| 作业管理 | 更正已发布要求（UC-02） | `reviseAssignment` | `POST /api/assignments/{assignmentId}/revisions` |
| 提交与封存 | 首次提交作品（UC-04） | `submitWork` | `POST /api/assignments/{assignmentId}/submissions` |
| 提交与封存 | 替换已提交作品（UC-05） | `replaceWorkVersion` | `POST /api/submissions/{submissionId}/versions` |
| 提交与封存 | 查看本人提交的历史版本（UC-05、UC-06） | `listSubmissionVersions` | `GET /api/submissions/{submissionId}/versions` |
| 提交与封存 | 核对本人提交回执（UC-06） | `getMySubmissionReceipt` | `GET /api/assignments/{assignmentId}/submissions/me` |
| 作业问答 | 查看问题列表（UC-07、UC-08） | `listQuestions` | `GET /api/assignments/{assignmentId}/questions` |
| 作业问答 | 提交作业疑问（UC-07） | `createQuestion` | `POST /api/assignments/{assignmentId}/questions` |
| 作业问答 | 设置问题是否向同学公开（UC-07） | `updateQuestionVisibility` | `PATCH /api/questions/{questionId}/visibility` |
| 作业问答 | 发布统一答复（UC-08） | `publishAnswer` | `POST /api/questions/{questionId}/answers` |
| 作业问答 | 查看可见统一答复（UC-09） | `listVisibleAnswers` | `GET /api/assignments/{assignmentId}/answers` |
| 作业问答 | 通过直链查看单条答复（UC-09） | `getAnswer` | `GET /api/answers/{answerId}` |
| 私有文件存储 | 鉴权读取作品文件 | `readAuthorizedWorkFile` | `GET /api/work-versions/{versionId}/file` |
| 互评分配 | 设置人数与期限并检查 | `checkReviewCount` | `PUT /api/assignments/{assignmentId}/review-check` |
| 互评分配 | 整批分配并发布互评 | `publishReviewRound` | `POST /api/assignments/{assignmentId}/review-publication` |
| 匿名访问 | 查看本人任务 | `listMyReviewTasks` | `GET /api/assignments/{assignmentId}/review-tasks/me` |
| 匿名访问 | 查看本人匿名任务详情 | `getMyReviewTask` | `GET /api/review-tasks/{taskId}` |
| 身份审计 | 核对身份并留审计 | `queryReviewIdentity` | `POST /api/assignments/{assignmentId}/review-identity-queries` |
| 评阅反馈 | 提交评语 | `submitReviewFeedback` | `POST /api/review-tasks/{taskId}/feedback` |
| 评阅反馈 | 查看按维度和位置组织的反馈 | `listAuthorFeedback` | `GET /api/submissions/{submissionId}/feedback` |
| 评阅反馈 | 查看反馈及封存定位 | `getFeedback` | `GET /api/feedback/{feedbackId}` |
| 评语讨论 | 查看私有评语讨论 | `listFeedbackMessages` | `GET /api/feedback/{feedbackId}/messages` |
| 评语讨论 | 追问或回复 | `postFeedbackMessage` | `POST /api/feedback/{feedbackId}/messages` |
| 漏评补派 | 查看漏评清单 | `listMissingReviews` | `GET /api/assignments/{assignmentId}/missing-reviews` |
| 漏评补派 | 为缺评席位补派 | `reassignReviewSlot` | `POST /api/review-slots/{slotId}/reassignments` |
| 漏评补派 | 查看补派历史 | `listReassignments` | `GET /api/review-slots/{slotId}/reassignments` |
| 迟交处理 | 查看待处理迟交意见 | `listLateFeedback` | `GET /api/assignments/{assignmentId}/late-feedback` |
| 迟交处理 | 采纳或舍弃迟交 | `decideLateFeedback` | `PUT /api/feedback/{feedbackId}/late-decision` |
| 邮件通知 | 查看邮件投递状态 | `getNotificationDelivery` | `GET /api/reassignments/{reassignmentId}/notification` |
| 邮件通知 | 重试原邮件待办 | `retryNotificationDelivery` | `POST /api/reassignments/{reassignmentId}/notification-retry` |
| 修订回应 | 上传独立修订草稿 | `uploadRevisionDraft` | `POST /api/submissions/{submissionId}/revision-drafts` |
| 修订回应 | 保存本版反馈回应 | `saveRevisionResponse` | `PUT /api/revision-versions/{revisionVersionId}/responses/{feedbackId}` |
| 修订回应 | 确认提交修订稿 | `submitRevision` | `POST /api/revision-versions/{revisionVersionId}/submit` |
| 版本对照 | 列出可选修订版本 | `listRevisionVersions` | `GET /api/submissions/{submissionId}/revision-versions` |
| 版本对照 | 按所选版本核对修订 | `getRevisionDetail` | `GET /api/revision-versions/{revisionVersionId}` |
| 版本对照 | 对照封存初稿与指定修订版 | `compareRevision` | `GET /api/revision-versions/{revisionVersionId}/comparison` |

<a id="deployment"></a>

## 2. 部署设计

### 2.1 部署图与通信边界

![图 1 研改客户端、单机服务器、容器网络与邮件服务](deployment/deployment.png)

Web 容器监听 80 端口，宿主机通过 WEB_BIND 和 WEB_PORT 设置访问地址。Nginx 对前端路由回退到 index.html，将 /api/、/healthz 和 /readyz 转发到 api:8080。浏览器不直接连接数据库或挂载作品卷。

| 路径 | 协议与地址 | 边界和故障处理 |
| --- | --- | --- |
| 浏览器 → Web | 默认 HTTP 127.0.0.1:8080 映射至 web:80 | 默认仅本机访问。局域网演示时显式绑定指定网卡，限制入站来源，使用虚构数据。图中客户端是逻辑角色，可与服务器位于同一电脑。 |
| Web → API | Nginx 将 /api/、/healthz 和 /readyz 转至 api:8080 | 前端资源由 Web 容器提供。API 不对宿主机直接发布端口。代理失败先检查容器健康状态与服务名。 |
| API → PostgreSQL | Compose 内部网络 db:5432 | 数据库就绪后，API 容器先运行 `db migrate`，迁移成功后才启动 HTTP 服务。设置事务超时，失败回滚，不能向前端返回成功回执。 |
| API → 私有文件卷 | API 独占挂载 `private_files:/data/files` | 路径由服务端生成，禁止 Web 静态公开。下载前逐次校验任务和身份。文件不可读时返回错误，不用最新版替代。 |
| 邮箱验证 → Resend | Resend API，HTTPS 443，POST /emails | M1 在事务外调用并核对受理结果，失败保留旧地址，不进入补派重试。 |
| 补派提醒 → Resend | Resend API，HTTPS 443，POST /emails | 投递器与 API 同进程，事务提交后异步发送。失败只重试投递，不撤销补派。 |

### 2.2 启动、升级与恢复

部署顺序为校验配置、备份数据库和文件、执行迁移、启动服务、检查健康接口、执行真实交稿冒烟测试。`/healthz` 仅确认 HTTP 进程存活。`/readyz` 检查数据库连接、迁移状态及 `STORAGE_DIR` 下临时文件的写入、回读和清理。依赖异常返回 503，恢复后再次探测应返回 200。回退前先核对旧程序与当前表结构是否兼容，恢复数据时使用同一备份批次。

**部署与恢复**　Vue 静态文件由 Nginx 提供，HTTP 处理器、业务服务和扫描任务在同一 Go 进程运行。数据库保存任务进度和版本引用，作品内容在独立私有卷。重启时先核对迁移版本和卷可读性，再启用请求与补扫。恢复备份必须使用同一批次的库和卷，按回执抽查摘要后再开放下载。定时任务直接调用应用服务，和人工操作复用状态检查；独立进程的引入以扫描积压或请求延迟的实测结果为依据。

<a id="plan"></a>

## 3. 迭代计划与验收标准

每轮五个工作日，以首次开发日为第 1 天。每轮结束时按[测试计划](test-plan.md)验证新增功能，并回归已交付流程。

| Milestone | 工作日 | 目标版本 | 阶段成果 |
| --- | --- | --- | --- |
| M1 | 第 1 至 5 天 | v0.1.0 | 教师录入学生并发布作业，学生能够查看要求、提问、交稿和核对回执。 |
| M2 | 第 6 至 10 天 | v0.2.0 | 根据封存稿分配互评任务，让学生在匿名条件下提交、查看和讨论反馈。 |
| M3 | 第 11 至 15 天 | v0.3.0 | 补齐漏评并保留处置历史，让教师按原评语核对修订结果。 |

<a id="m1"></a>

### 3.1 M1 - 账号与课程成员、发布作业、答疑与交稿

- 初始化课程与教师账号，由教师单个录入或批量导入学生，不开放自主注册。支持首次改密与验邮激活、日常改密、双码换绑、自助找回、退出和按作业授权助教。
- 教师发布和更正作业要求，保留历史版本。学生可实名或匿名提问，教师与授权助教可限定答复的可见范围。
- 支持上传、替换、授权下载和回执查询。截止时封存最后一次成功提交的版本，服务重启后补扫到期作业。
- 完成数据库初始化、私有文件存储、自动检查、演示环境部署与回退。

**验收标准**　按[账号专项检查](test-plan.md#m1-identity)核对名单导入、受限会话、激活、换绑、改密和自助找回密码。用教师、助教和学生的独立会话完成发布到交稿的全流程。越权用户无法读取受限答复；重复提交不增加版本，非法换稿不覆盖旧稿。重启后四份封存稿的版本、摘要与回执一致，可供下一轮分配。

<a id="m2"></a>

### 3.2 M2 - 匿名互评与讨论

- 核验候选人数与评阅量，冻结评价维度，整批发布任务，排除自评和同稿重复分配。
- 评阅人按任务查看匿名封存稿，按评价维度和原文位置提交意见。反馈到期后向作者开放。
- 作者可逐条追问，原评阅人可匿名回复。实名查询单独授权并记录审计信息。

**验收标准**　四人每稿两评，生成八个席位和八项任务。并发发布不产生重复任务，失败不留下部分结果。页面、接口和文件下载均不暴露对方身份。其他学生不能进入讨论。另保留一份到期漏评样本供下一轮使用。

<a id="m3"></a>

### 3.3 M3 - 补派、修订与验收

- 识别漏评席位，筛选替补并处理原评阅人的迟交意见。同一席位只计一次有效结果。
- 通过 Resend 投递补派提醒，支持状态查询和失败重试，邮件故障不影响站内任务。
- 作者记录采纳情况、理由和修改位置，提交独立修订版本。教师可对照封存稿、评语以及各版回应。
- 支持数据库与私有作品卷联合备份、恢复和一致性检查。

**验收标准**　并发补派只产生一项替补任务，重复投递不重复派单。切换两份修订稿时原评语仍指向封存稿，修改与删除说明分别对应所选版本。恢复备份后回执、文件摘要与反馈关联一致。

<a id="review"></a>

### 3.4 迭代交付与回顾

每轮验收后记录实际交付及与计划的差异，注明演示版本、参与人、验收结论和证据编号。回顾时选定一项改进，写明负责人、验证时间和通过条件，在下一轮开始时复核。

| 阶段 | 实际交付与调整 | 演示版本与参与人 | 验收结论与证据 | 回顾与改进 |
| --- | --- | --- | --- | --- |
| M1 | 待执行 | 待演示 | 待验收 | 待回顾 |
| M2 | 待执行 | 待演示 | 待验收 | 待回顾 |
| M3 | 待执行 | 待演示 | 待验收 | 待回顾 |

### 3.5 评审记录

| 评审对象 | 提交人 | 评审人及日期 | 结论与签字 | 整改证据 |
| --- | --- | --- | --- | --- |
| 第 7 课详细设计 v1.0 与迭代可行性 | 郭芷烟 | 待课堂评审 | 待签字 | 跟踪任务 #125 |
| 部署与就绪检查 v1.2 | 郭芷烟 | 张子原（待评审） | 待签字 | [#129](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/129)，[修订范围](../CHANGELOG.md#ci-readiness) |
| 账号与成员修订 v1.1 | 赵睿妍 | 赵晨瑞（待评审） | 待签字 | [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142)，[修订内容与评审范围](../CHANGELOG.md#account-rules) |
| 账号激活与恢复 v1.3 | 郭芷烟 | 张子原（待评审） | 待签字 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |
