# 研改 - 详细设计规约与迭代计划

**版本** v1.0 | **状态** 文本定稿，待课程评审签字 | [任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125) | [变更记录](../CHANGELOG.md)

## 1. 实现范围

按三个可运行增量组织开发。M1 形成可追溯的封存稿，M2 以封存稿分配任务并收集匿名反馈，M3 处理缺评和修订验收。每轮交付包含页面、服务、迁移和测试。

[迭代计划](#plan) / [第一轮](#m1) / [第二轮](#m2) / [第三轮](#m3) / [测试计划](test-plan.md) / [设计评审](#review) / [接口分配表](#routes)

依据为 [SRS](../02-requirements/SRS.md)、[概要设计](../04-high-level-design/high-level-design.md)、[ADR](../04-high-level-design/architecture-decisions.md)及 [OpenAPI](../04-high-level-design/api/openapi.yaml)。下列 Go 接口是拟实现的内部边界，HTTP 字段和响应码以分卷契约为准。

| 迭代 | 构件与实现章节 | 必需的公共能力 |
| --- | --- | --- |
| M1 | [身份认证](#component-01)、[权限管理](#component-02)、[作业管理](#component-03)、[答疑](#component-04)、[文件存储](#component-05)、[提交与封存](#component-06) | 会话、授权、数据库、文件卷、封存调度、CI 与部署 |
| M2 | [互评分配](#component-07)、[匿名访问](#component-08)、[评阅反馈](#component-09)、[评语讨论](#component-10)、[身份审计](#component-11) | 并发事务、匿名投影、发布调度、审计与回归 |
| M3 | [漏评补派](#component-12)、[迟交处理](#component-13)、[Resend 邮件通知](#component-14)、[修订回应](#component-15)、[版本对照](#component-16) | 迟交裁决、可靠投递、版本定位、备份恢复 |

<a id="plan"></a>

### 迭代计划

以课堂确认后的首个工作日为第 1 天。三轮各五个工作日，共 15 个工作日。各轮第 3 天检查核心流程，第 4 天完成联调和独立验收，第 5 天复测、评审与回顾。若预计无法按期完成，及时记录受影响的任务、依赖和调整方案，未通过验收的功能不计入交付。

| Milestone | 计划窗口 | 依赖与完成标志 |
| --- | --- | --- |
| M1 / v0.1.0 | 第 1-5 个工作日 | 从空库启动，完成教师发布到学生获得有效回执的全流程，保留封存样本。 |
| M2 / v0.2.0 | 第 6-10 个工作日，依赖 M1 | 在 M1 的封存样本上完成任务分配、匿名评阅和追问，保留一条待补派任务。 |
| M3 / v0.3.0 | 第 11-15 个工作日，依赖 M2 | 使用 M2 的漏评和意见数据补派、修订、验收并完成恢复演练。 |

各轮以[用户故事](../01-research/user-stories.md)和 [SRS 第 4、5 节](../02-requirements/SRS.md)为验收依据。Milestone 描述列明目标、截止日、验收人、关联任务及本轮验证表。计划日期随课堂确认结果调整，表中版本为拟发布的 Git Tag。

| 里程碑 | 中途检查 | 完成时交给下一阶段的材料 |
| --- | --- | --- |
| [M1](#m1) | 本轮第 3 天用两个独立会话演示 US-01、03、04、06。教师发布，学生查看并上传，重新登录后凭回执核对文件、版本和时间。 | 记录 A 至 D 四份封存稿的版本号、文件摘要和回执编号。保存可重复导入的脱敏样本，供 M2 对照升级前后数据。 |
| [M2](#m2) | 本轮第 3 天让四名学生各评两份。核对分配名单、匿名下载和反馈发布前后的可见范围。 | 分别保存全评和缺一席两组样本。前者用于修订，后者记录原任务、截止时间及合格替补，供 M3 补派。 |
| [M3](#m3) | 本轮第 3 天模拟通知失败、原评阅人迟交和替补交评，核对站内任务与有效数。 | 留存两版修订、逐条回应、对照结果及恢复记录。用发布版本按演示脚本复现完整流程。 |

每轮结束由客户视角成员确认验收结果，在[迭代记录](../06-devops/iterations/)对照计划列出已完成、未完成及原因，记录下一轮改进措施。首个可运行版本须提供同一提交的 Actions 成功记录、版本标签和演示步骤。

## 2. 部署与通信

![图 1 研改客户端、单机服务器、容器网络与邮件服务](deployment/deployment.png)

[编辑部署图](deployment/deployment.drawio) / [Compose 配置](../../compose.yaml) / [Nginx 配置](../../deploy/nginx.conf) / [部署手册](../06-devops/operations/deployment.md)

| 路径 | 协议与地址 | 边界和故障处理 |
| --- | --- | --- |
| 浏览器 → Web | 默认 HTTP 127.0.0.1:8080 映射至 web:80 | 默认仅本机访问。局域网演示时显式绑定指定网卡，限制入站来源，使用虚构数据。图中客户端是逻辑角色，可与服务器位于同一电脑。 |
| Web → API | Nginx 将 /api/ 与 /healthz 转至 api:8080 | 前端资源由 Web 容器提供。API 不对宿主机直接发布端口。代理失败先检查容器健康状态与服务名。 |
| API → PostgreSQL | Compose 内部网络 db:5432 | 数据库容器与持久卷已配置，业务连接待实现。设置事务超时，失败回滚，不能向前端返回成功回执。 |
| API → 私有文件卷 | 规划由 API 独占挂载 | 路径由服务端生成，禁止 Web 静态公开。下载前逐次校验任务和身份。文件不可读时返回错误，不用最新版替代。 |
| 通知投递 → Resend | Resend API，HTTPS 443，POST /emails | 投递器与 API 同进程，事务提交后异步发送。失败只重试投递，不撤销补派。 |

部署顺序为校验配置、备份数据库和文件、执行迁移、启动服务、检查健康接口、执行真实交稿冒烟测试。健康接口成功只能说明请求链路可达。回退前先核对旧程序与当前表结构是否兼容，恢复数据时使用同一备份批次。

### 2.1 从空库启动到可运行服务

以下为开发目标。当前仓库已有 cmd/server、internal/httpapi、Vue 入口、Nginx、Compose 和健康检查。业务包、迁移、登录页面、文件卷和投递器仍需实现。所有包均在同一 Go 进程内装配。下文的包名约定相对 internal/，前端模块相对 web/src/features/。每个业务包至少提供服务接口、仓储适配器和对应测试。

| 首次接入 | 公共模块 | 实现与交付标准 |
| --- | --- | --- |
| M1 | 配置与进程生命周期 | cmd/server 在监听前读取配置、校验数据库连接、迁移版本和作品卷写权限。必需项缺失时指出变量名并停止启动。收到退出信号先停止接收新任务，等待进行中的请求后关闭连接池。 |
| M1 | 数据库与迁移 | platform/postgres 提供连接池和事务执行器。只允许应用服务决定提交或回滚。版本化脚本由独立迁移命令执行，应用启动只检查版本。 |
| M1 | HTTP 与错误处理 | httpapi 负责请求号、异常恢复、来源检查、会话解析、请求体限长和统一错误体。校验资源级权限后才返回数据。未知错误只返回请求号和安全提示。 |
| M1 | 时间与调度 | platform/clock 提供可替换时钟。调度器启动时补扫到期作业，之后周期扫描。M2 扩展到任务过期和反馈发布，M3 增加待办重试。重复扫描不能产生新业务记录。 |
| M1 | 幂等与并发 | platform/idempotency 用持久化唯一键协调重复请求。文件先写私有区，数据库事务只写引用。M2 采用作业、轮次、席位、任务的固定加锁顺序。 |
| M1 | 前端公共层 | web/src/api 封装同源请求、错误解析和取消操作。初始化会话后再进入页面。切换课程或账号清除缓存，上传状态区分选择文件、上传中、已获回执和失败。 |
| M1 | 日志与运行检查 | 记录请求号、路由模板、耗时和错误码。禁止输出令牌、文件内容、评语和邮件正文。保留 /healthz 存活检查，拟增 /readyz 检查数据库、迁移与文件卷。外部邮件失败不阻断交稿。 |
| M1–M3 | 自动化验证与交付 | 每次 PR 检查 Go、前端、空库迁移和容器启动。M2 增加多账号越权和并发测试，M3 加入 Resend 故障注入和恢复演练。仅受保护主分支的可信提交部署到隔离演示机。 |

### 2.2 数据库演进与跨轮依赖

按[迁移约定](../../migrations/README.md)提供同号 up/down 文件。下列是建议的迁移批次，编号在合并前核对。业务库和测试库隔离，虚构演示数据单独导入。每一批均需从空库及上版库分别升级，并验证数据约束和回退结果。

| 轮次与批次 | 建表顺序 | 迁移验证 |
| --- | --- | --- |
| M1 / 000001–000003 | 账号及会话 → 课程成员 → 作业与要求版本 → 维度及格式 → 作业授权与问答 → 提交、文件版本、回执及幂等记录 | 先建主表再补当前版本与封存稿外键。禁止指向其他作业或其他提交的版本。脚本重复初始化不能新增相同成员。 |
| M2 / 000004–000005 | 轮次 → 席位 → 任务 → 反馈与定位 → 有效结果 → 讨论与身份审计 | 上一版交稿与回执可读。验证同一席位的有效结果唯一，任务不能跨轮引用维度。 |
| M3 / 000006–000007 | 补派记录 → 投递待办 → 修订版本 → 回应与定位 | 保留原任务和历史意见。验证同一补派仅有一条待办，同一修订稿对每条意见只有一条回应。 |

**迁移前必须确认的新增设计**

- 认证与授权：补齐账号、会话、独立作业授权和授权变更记录。已有 course_members、assignment_qa_staff 继续复用。首版采用初始化与管理命令配置班级、名单及授权，不假设已有管理页面。
- 生命周期：补充可持久化的封存完成标记和修订期起止时间，明确由谁设置、起止顺序和过期规则。班级或作业缺少必要配置时拒绝开启对应阶段，不能默认永久开放。
- 工程数据：补充幂等请求摘要、成功响应和过期策略，邮件待办增加供应商消息编号、首次尝试时间及请求快照。保存周期与脱敏规则在迁移评审时确认。
- 接口缺口：本规约新增的会话与就绪检查为提案。OpenAPI 目前只覆盖附录 41 个操作。新增字段、HTTP 入口及错误码须先更新契约和测试，不能由前端自行推定。

### 2.3 事务与运行约束

身份来自会话，调用者不能通过请求体指定自己是教师。写请求检查来源、课程成员资格、作业授权及目标资源归属。向学生返回白名单字段，隐藏真实身份、原始文件名、存储键和审计数据。上传前提醒用户去除文件内容中的署名。

写入采用 UTC 服务端时间。先鉴权再读取幂等结果，按调用者、方法、资源和请求键隔离，保存请求摘要及成功响应。同键同参重放首次结果，同键异参拒绝。幂等记录与业务写入同事务提交，不能只保存在内存中。对于契约尚未定义的请求键或错误码，先更新契约再对外提供。

**落库前核对**　概要图把有效任务画在席位上，领域字典使用 review_slot_results 表。建议物理实现采用后者，由 slot_id 主键保证唯一，按 feedback_id 追溯任务。禁止同时维护两个可写的有效结果来源。迁移前由 ENG-03 核对并统一总图、字典及契约，保留评审决定。

<a id="m1"></a>

## 3. M1 - 发布作业、答疑与交稿

**实施顺序**　第 1 天完成空库迁移、演示账号及接口约定，并配置开发分支推送自动运行单测。第 2 天并行开发会话与授权、作业发布、文件存储和交稿页面。第 3 天联调发布、上传及回执查询，演示后核对剩余风险。答疑、换稿与封存自第 2 天起并行推进，第 4 天完成联调并由客户视角成员执行[M1 验收测试](test-plan.md#m1)。第 5 天修复缺陷、回归测试并评审，验收通过后发布版本，保留封存样本并回顾。

**验收标准**　AT-01 至 AT-03、IT-01 至 IT-03 和 IT-08 全部通过。教师和学生用不同会话操作，回执能在刷新后重新读取。重放提交不增版本，非法替换不覆盖旧稿，越权答复链接不可读。执行 NFC-02、03 的交稿与答疑部分，并完成回执可用性试用。提交 CI 记录、迁移与回退记录、回执及封存结果。

**风险预案**　若开发机环境不一致，先在指定演示机复现。若进度不足，优先保留 US-01、03、04、06 端到端流程，其他事项记录调整原因和补交节点。调整须重新确认，不能将未测功能记为通过。

第一条演示路径是教师发布、学生查看和交稿、教师核对封存结果。安排 US-01 至 US-09，补齐要求更正、答疑权限、换稿和回执。先明确身份、数据和契约，再分头接入页面和服务。

| Task | 交付结果 | 验收证据 |
| --- | --- | --- |
| ENG-02 | 固定工具版本、配置样例及一键启动 | 第二位成员在空目录按 README 启动，检查页面、API 和数据库健康状态。 |
| ENG-03 | 建立数据库迁移、约束和可重复导入的演示数据 | 空库迁移成功，重复初始化无重复记录，能恢复备份。先核对新旧 ER 图字段差异。 |
| ENG-04 | 登录、退出、会话校验和课程级授权 | 教师、助教与四名学生可切换测试，过期会话与跨班请求被拒绝。 |
| ENG-05 | 统一前后端接口约定、错误体、时区与日志 | 核对 OpenAPI 示例及前端处理，失败请求可按请求号追踪，日志不含凭据和作品正文。 |
| ENG-06 | 私有文件存储和授权下载 | 非法类型、过大文件和越权下载均失败，写入失败不留下有效回执。 |
| ENG-07 | 自动单测、前端检查、数据库集成测试与 Compose 冒烟测试 | 留存一次失败及修复后的 Actions 记录，报告核心模块覆盖率。 |
| ENG-08 | 固定演示机与隔离测试库，可信主分支自动部署 | 发布候选提交后能核对版本、执行交稿冒烟测试并回退。记录部署失败处置步骤。 |
| ENG-09 | 交稿封存实现与设计复核 | 列明事务边界、截止判定、重复请求和失败恢复，关联实现测试与正式评审记录。 |
| ENG-18 | 课程成员及作业级授权 | 配置、撤销同一助教的单项权限，比较两份作业的访问结果，核验审计。 |
| ENG-19 | 账户初始化、会话契约及前端公共请求层 | 补齐会话接口，切换账号后缓存失效，登录过期保留必要提示。 |
| ENG-20 | 运行时配置、就绪检查、迁移与调度恢复 | 冷启动校验依赖，重启补扫到期记录，同一作业不会二次封存。 |
| ENG-21 | 请求幂等、错误映射和孤立文件清理 | 模拟响应丢失、数据库回滚和提交结果不明，分别复核回执与文件。 |

**交付边界**　教师发布一份作业，学生登录后查看要求、提问、取得回执，截止后系统能提供一组不可变的封存稿。首个联调目标为 US-01、03、04、06，使用真实数据库完成一次发布到查回执的操作。随后接入换稿、答疑和截止封存。

**联调顺序**　建立基础运行环境 → 身份认证与课程授权 → 作业发布和查看 → 文件存储、交稿与回执 → 答疑、换稿和封存。答疑可在作业发布接口稳定后并行开发。

<a id="component-01"></a>

### 3.1 C01 - 身份认证

后端 `internal/identity` | 前端 `web/src/features/session` | 任务 ENG-04 | 验收 IT-01

**接口**　拟增会话接口，见下表。

**账号来源。** 首版通过独立初始化命令导入虚构账号、课程和成员，不开放注册。新增 accounts(id, login, password_hash, email, active) 与 sessions(token_hash, account_id, expires_at, revoked_at)。login 与 token_hash 分别唯一，course_members.account_id 引用 accounts.id。账号只表示登录身份，角色从目标课程读取。

**内部接口。** Login(ctx, login, password) 校验可用账号并签发新会话。Resolve(ctx, cookie) 只返回账号 ID 和会话有效期。Logout(ctx, cookie) 撤销当前会话。数据库只存令牌摘要。退出后清空页面缓存，后退或刷新不得显示上个用户的作业和评语。

现有业务契约声明 SESSION Cookie，未定义登录入口。M1 首项契约工作是补充以下三个接口及集成测试，经评审后再接页面。它们不计入附录的 41 个已定义操作。

| 拟增入口 | 成功行为 | 失败行为 |
| --- | --- | --- |
| POST /api/session | 校验预置账号，轮换随机会话标识，写 HttpOnly、SameSite=Lax 的 SESSION Cookie，返回当前用户。 | 认证失败统一返回 401，不区分账号是否存在。 |
| GET /api/session | 返回当前用户可选课程及角色，供路由初始化。 | 会话过期返回 401，前端清除本地身份缓存。 |
| DELETE /api/session | 服务端撤销会话并清除 Cookie，返回 204。 | 重复退出仍返回 204。 |

预置账号使用虚构数据，口令只保存成熟密码库生成的哈希。会话表保存标识摘要、账号、到期与撤销时间。HTTPS 环境启用 Secure。写请求校验 Origin。每次访问先核实当前课程成员有效，再检查作业权限和资源归属。前端隐藏按钮不能替代服务端鉴权。

前端从会话恢复后加载作业列表。请求封装统一解析 code、message、details。400 保留用户输入，401 引导登录，403/404 清除无权查看的旧数据，409 刷新服务端状态并提示用户确认。上传使用 multipart/form-data 的 file 字段。超时重试同一操作时复用原请求键，换文件必须换键。对 int64 ID 使用无损解析，禁止转换成可能丢失精度的普通数字。

<a id="component-02"></a>

### 3.2 C02 - 权限管理

后端 `internal/access` | 前端 `web/src/features/access` | 任务 ENG-18 | 验收 IT-02

**接口**　内部授权服务，供所有业务入口调用。

**入口。** Authorize(ctx, accountID, action, resourceID) 由服务端按资源反查作业和课程。返回包含 memberID、assignmentID、action 的授权上下文。无会话返回 401，已登录但无权执行动作返回 403，资源存在性需要保密时按契约返回 404。默认拒绝未登记的动作。

| 操作 | 权限依据 | 代码检查位置 |
| --- | --- | --- |
| 发布与更正 | 有效教师成员及作业管理权限 | 锁定作业后核对 course_members.can_manage_assignments。 |
| 答疑 | 本作业 assignment_qa_staff | 写答复前重查，不能从其他作业继承。 |
| 交稿、换稿、看回执 | 有效学生且为目标提交的作者 | 从会话确定作者，忽略客户端传入的身份。 |
| 互评配置、补派和迟交裁决 | 任课教师或具备 review_manage 的助教 | 不推导出身份查询权。 |
| 身份查询、查修订、读私有讨论 | 分别判断 identity_read、revision_read、discussion_read | 教师与助教按契约逐项判定，私有讨论单独授权。 |
| 读取匿名作品、写评语 | 当前任务属于该成员，且所请求版本是席位绑定的封存稿 | 在查详情、下载和写入三个入口重复检查。 |

**授权维护方案。** 拟新增 assignment_grants(assignment_id, member_id, capability, granted_by, granted_at)，前三列为联合主键。继续使用已有答疑授权表，避免两个写入来源。首版通过管理命令 grant/revoke 维护，校验授权者、成员和作业同属一门课程，修改与审计同事务保存。命令与表均须先经评审。撤权后下一次请求立即生效，不把权限永久写入会话。前端按能力隐藏操作，禁止依赖按钮状态授权。

<a id="component-03"></a>

### 3.3 C03 - 作业管理

后端 `internal/assignment` | 前端 `web/src/features/assignments` | 任务 US-01 至 US-03 | 验收 AT-01

**接口**　`listCourseAssignments`、`createAssignmentDraft`、`getAssignment`、`saveAssignmentDraft`、`publishAssignment`、`listAssignmentRevisions`、`reviseAssignment`

**页面与命令。** 列表按课程查询，学生只见已发布作业。编辑页把创建、保存、发布拆成独立操作。接口接收 title、description、format、deadline、timezone、criteria。草稿保存按契约提交完整字段结构，发布时再检查内容。更正提交 baseVersion、summary 和变动字段，版本过期返回 409，页面保留输入并显示最新版本供人工合并。

**数据约束。** 作业行保存草稿或当前要求引用。一个版本对应独立的允许格式和评价维度列表。版本号在同一作业内唯一。首次发布时在同一事务建立问答区并登记可答疑的任课教师。学生读取当前要求时显示时区和更新时间，历史页按版本倒序展示。

**发布与更正**　草稿允许缺项，发布时一次检查标题、正文、时区、未来截止时间、格式、字节上限和评价维度。锁定作业行，确认教师权限与草稿状态，写 V1 及其格式和维度，再切换当前要求引用。更正时追加 V2，保存发布者、时间和更正摘要。已被互评轮次引用的维度不得覆盖。发布失败保留草稿，前端逐字段显示原因。

<a id="component-04"></a>

### 3.4 C04 - 答疑

后端 `internal/qa` | 前端 `web/src/features/questions` | 任务 US-07 至 US-09 | 验收 AT-03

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

### 3.5 C05 - 文件存储

后端 `internal/storage` | 前端 `web/src/features/files` | 任务 ENG-06 | 验收 IT-03

**接口**　`readAuthorizedWorkFile`

**内部接口。** Stage(ctx, stream, limits) 返回临时键、实际字节数、格式和摘要。Promote(ctx, tempKey) 返回不可变存储键。Open(ctx, key) 返回只读流。Discard(ctx, tempKey) 清除未入库文件。业务构件持有版本 ID，只有存储适配器解析实际路径。

1. 为 API 容器挂载独立作品卷，按随机键分目录。上传流边读边限长，核对允许扩展名和实际格式，不使用原文件名拼路径。超过上限返回 413，类型不支持返回 415。Web 层的上传上限须覆盖业务允许的最大请求和表单开销。
2. 临时文件与目标文件使用同一卷。校验完成后原子移动到不可变键，再由提交或修订构件写 work_versions.storage_key。数据库回滚后仅清理可确认无引用的对象。进程重启后扫描超出保留期的孤立文件，先核对引用，禁止误删正在写入的文件。
3. 下载按 versionId 反查提交、作业和权限。M1 支持作者读取本人版本，M2 限评阅人读取本人任务封存稿，M3 增加教学人员查阅正式修订稿。学生下载他人作品统一使用匿名文件名，响应设置 Cache-Control: private,no-store。
4. 文件丢失时返回不可读错误并记录请求号及版本号，不能返回空内容作为成功结果。上传页提示去除正文、文件属性中的身份信息，系统生成的匿名文件名不能消除正文署名。

<a id="component-06"></a>

### 3.6 C06 - 提交与封存

后端 `internal/submission` | 前端 `web/src/features/submissions` | 任务 US-04 至 US-06 | 验收 AT-02

**接口**　`submitWork`、`replaceWorkVersion`、`listSubmissionVersions`、`getMySubmissionReceipt`

提交页显示当前稿、历史版本和回执，只有服务端返回成功回执后才显示“已提交”。断网后先查询本人回执，不根据浏览器上传进度判断成功。封存扫描与发布前复核共用 Seal 方法。

对应 [UC-04](../02-requirements/SRS.md#uc-04) 至 UC-06、NFC-03。[数据字典](../04-high-level-design/database/course-submission.md) / [接口分卷](../04-high-level-design/api/course-submission.yaml)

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

#### 3.6.1 写入算法

1. 从会话取成员身份，预查作业配置。限制上传字节数，校验格式，流式计算摘要。原文件名只做元数据，实际文件以随机存储键写入私有区域。
2. 确认文件可读后开启事务。先锁作业记录，再按提交记录编号加锁。首交通过作业与作者的唯一约束避免并发插入两份提交记录。上传期间不持有数据库锁。
3. 复核身份与幂等键。已成功的同参请求返回原回执。新操作按最新要求重新检查文件、允许换稿标志、封存状态和截止时间，不能沿用上传开始时间。
4. 在锁内计算下一版本号，写入 work_versions，更新 submission_records.current_version_id，增加 submission_receipts。保存时再次用数据库实时时钟检查截止，等于截止即拒绝。任一步失败均回滚。
5. 提交成功后返回回执。若响应丢失，客户端用原请求键查询或重放。数据库提交结果不明时先查幂等记录，不能直接删除文件。定期清理过期且无数据库引用的孤立文件。

#### 3.6.2 状态与并发

| 起始状态 | 事件 | 最终状态与不变量 |
| --- | --- | --- |
| 未提交 | 文件无效或写入失败 | 无回执、无有效版本。 |
| 已提交 V1 | 成功换稿 | 当前稿为 V2，V1 与旧回执仍可查。 |
| 已提交 V1 | 换稿与封存竞争 | 若 V2 在截止前成功保存则封存 V2，否则仍封存 V1。 |
| 已封存 | 再次扫描、重复请求或新换稿 | 仅同参成功请求可重放旧结果，新换稿不生效，封存引用不变。 |

Seal 与交稿采用同一加锁顺序。到期后按记录 ID 升序读取有效提交，只写入尚未设置的 sealed_version_id。缺交者不生成空作品。封存完成标记与整批引用一起提交。任务发布只读封存清单，修订稿另存，不更新交稿回执。

**M1 交接**　执行 AT-01 至 AT-03，交付四名学生的封存稿、冻结要求版本及回执。确认新环境能从迁移和演示脚本重建同一数据集。

本轮测试步骤与通过条件见 [M1 验收与集成检查](test-plan.md#m1)。

<a id="m2"></a>

## 4. M2 - 匿名互评与讨论

**实施顺序**　先验证分配算法与并发事务，再开放匿名读取、定位反馈和讨论。第 3 天组织一次四人试评。使用两批独立数据，第一批完成全部任务，第二批保留一项到期未评。

**验收标准**　AT-04 至 AT-06、IT-04、IT-09 及 M1 回归全部通过。核验八项任务与八个席位，完成 NFC-01、02、03 的已接入场景、NFC-04 性能测试和 NFC-05 试用。附匿名检查结果、并发记录和各入口 P95。

**风险预案**　发现身份泄露立即停止该版本演示，检查页面、文件名和响应字段。分配失败回滚整轮，不手动补写任务掩盖错误。

安排 US-10 至 US-17。复用 M1 的封存稿，检查分配、阅读、反馈与匿名讨论。

| Task | 交付结果 | 验收证据 |
| --- | --- | --- |
| ENG-10 | 评阅分配实现与补派接口复核 | 明确席位唯一性、锁顺序、并发失败与重试，完成第二个核心构件的设计评审。 |
| ENG-11 | 身份隔离、匿名下载与审计 | 对照学生与教师响应，检查元数据、文件名、直链及身份查询审计。 |
| ENG-12 | 定时截止、结果发布与幂等处理 | 模拟边界时间及重复执行，验证任务与有效反馈不重复。 |
| ENG-13 | 跨角色自动回归 | 四名学生完成八个任务，回放禁止自评、越权访问、匿名追问等场景。 |
| ENG-22 | 任务代次和定时发布的并发校验 | 两个执行者同时扫描，已发布反馈不重复，学生端不提前可见。 |

**交付边界**　从 M1 读取封存稿和对应的要求版本，产生可核对的评阅任务。评阅人按原文位置提交意见，作者在发布时间后阅读和追问。M2 先建立席位、任务、意见及有效结果，M3 复用这些记录补派。

**联调顺序**　冻结候选名单 → 分配任务 → 验证匿名下载 → 写反馈并定时发布 → 开放讨论。身份审计与匿名访问一起开发，使用同一批测试账号反向验证权限。

<a id="component-07"></a>

### 4.1 C07 - 互评分配

后端 `internal/review/allocation` | 前端 `web/src/features/allocation` | 任务 US-10、11 | 验收 AT-04

**接口**　`checkReviewCount`、`publishReviewRound`

检查接口接收 targetPerWork、reviewDueAt、feedbackReleaseAt、discussionCloseAt。将配置与已封存名单一起校验，返回合格人数、上限和 valid。校验失败时只显示原因，不创建任务。配置页变更人数后清除旧结果，发布接口必须再检查一次。

对应 [UC-10](../02-requirements/SRS.md#uc-10) 至 UC-17、NFC-01 至 NFC-03。[互评契约](../04-high-level-design/api/review-revision.yaml) / [领域数据字典](../04-high-level-design/database/review-revision.md)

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

#### 4.1.1 分配算法

首版按每位有效提交者一份封存稿且均可互评设计。设有效人数为 n，每稿需要 k 位评阅人。仅当 1 ≤ k < n 时可以按以下方式分配。若后续增加回避关系，须重新验证候选集合，不能直接使用人数上限保证可分配。

```text
在事务内锁定作业与轮次，读取并核对最新封存清单
若同一轮已发布，返回已发布的同一结果（200），不再创建任务
将合格成员洗牌一次，得到数组 P
对每个位置 i，从 1 到 k 遍历偏移量 j
    取 P[i] 的封存稿，创建第 j 个席位
    指派 P[(i+j) mod n]，保存任务与席位关联
核验任务总数为 n*k，每稿无重复评阅人、无自评
保存发布状态与幂等结果，整体提交
```

例如顺序为 A、B、C、D 且 k=2，A 的作品由 B、C 评阅，B 由 C、D 评阅，C 由 D、A 评阅，D 由 A、B 评阅。每名成员收到两项任务。若生成第七项时写入失败，整轮回滚，学生看不到残缺的任务列表。

<a id="component-08"></a>

### 4.2 C08 - 匿名访问

后端 `internal/review/access` | 前端 `web/src/features/review-tasks` | 任务 US-12、ENG-11 | 验收 AT-05、NFC-01/02

**接口**　`listMyReviewTasks`、`getMyReviewTask`

**读取路径。** listMyReviewTasks 以当前成员过滤，返回任务号、匿名作品标识、状态和截止时间。getMyReviewTask 根据 taskId 反查 slotId 和 sealedVersionId。任务列表、直链、文件下载均调用同一资源校验。任务被替换后不再授予新的作品访问权，已公开历史讨论按原契约另行判断。

**输出约束。** 使用面向评阅人的专用响应结构，禁止直接返回数据库实体。匿名标识在同一任务上下文内稳定，不能反推出账号。页面、响应、缓存、下载名和错误信息均不得含对方姓名、学号、邮箱、成员编号及存储路径。

<a id="component-09"></a>

### 4.3 C09 - 评阅反馈

后端 `internal/review/feedback` | 前端 `web/src/features/feedback` | 任务 US-14、15 | 验收 AT-05

**接口**　`submitReviewFeedback`、`listAuthorFeedback`、`getFeedback`

评阅编辑器按轮次冻结的维度渲染，提交 criterionId、body、scope 和必要的位置数据。正文为空、维度跨版本或坐标超出原文一律拒绝，保留已填写字段。作者端只读取已发布意见，按维度和封存稿位置排序。

1. **提交意见。** 按轮次、席位、任务顺序加锁。校验评阅人、截止时间、维度归属、非空正文和定位范围。整篇意见不写局部坐标。局部意见必须能在封存稿定位，保留原文摘录。失败不清空前端已输入字段。
2. **计算有效数。** 首条有效意见写入席位结果，任务转 completed。后续同任务意见独立保存，按任务归组展示，不重复占用席位。重复请求只返回原成功结果。发布器与写操作共用锁顺序。达到 feedbackReleaseAt 后释放符合条件的意见，重复扫描只处理未发布记录。

作者使用 listAuthorFeedback 获取按维度组织的已发布意见，getFeedback 返回原定位及摘录。位置无效时保留摘录和提示，不能改用修订稿。

<a id="component-10"></a>

### 4.4 C10 - 评语讨论

后端 `internal/review/discussion` | 前端 `web/src/features/discussion` | 任务 US-16、17 | 验收 AT-06

**接口**　`listFeedbackMessages`、`postFeedbackMessage`

**接口与权限。** listFeedbackMessages 先验证反馈已发布且当前人属于讨论。作者可发送 question，对应有效任务的评阅人只能 reply 同一串中已存在的追问。获独立授权的教学人员可读不可代答，其他评阅人不能读写。

**事务与界面。** postFeedbackMessage 从会话推导发件人，锁定关联任务并复核当前权限、消息类型、目标追问和 discussionCloseAt。保存时间必须早于关闭时间。写入 review_discussion_messages 后按发送时间和编号排序返回。已关闭讨论可按权限阅读，发送失败保留输入，不将失败消息显示为已送达。

<a id="component-11"></a>

### 4.5 C11 - 身份审计

后端 `internal/review/audit` | 前端 `web/src/features/identity-audit` | 任务 US-13 | 验收 IT-04

**接口**　`queryReviewIdentity`

queryReviewIdentity 与匿名详情分离。教学人员从管理页选择目标，服务端核对 identity_read 与作业范围，按任务和封存稿反查真实关系。查到结果后先写 review_identity_audits，记录查询者、目标、时间，提交成功后才返回结果。

审计落库失败时请求失败且不返回真实身份。审计日志仅保存核查所需标识，通用请求日志不写入响应正文。身份结果不复用学生端缓存，离开管理页即清空。

**验收交接**　使用 AT-04 至 AT-06 验证人数不足、重复发布和私有讨论。准备两批数据，第一批全评并发布，第二批刻意留一个缺评席位。记录轮次、席位、任务与封存版本编号，供 M3 回归。

本轮测试步骤与通过条件见 [M2 验收与集成检查](test-plan.md#m2)。

<a id="m3"></a>

## 5. M3 - 漏评补派、通知与修订验收

**实施顺序**　先验证缺评识别、替补资格和通知，再接入逐条回应、修订与教师对照。末两天预留给并发、故障恢复和答辩演练。

**验收标准**　AT-07 至 AT-09、IT-05 至 IT-07、IT-10 至 IT-11、所有前轮回归和 NFC-01 至 NFC-06 全部通过。演示邮件失败后站内任务仍可完成，补派迟交只计一份有效结果，修订后能追溯原文。提交测试报告、恢复记录、演示脚本和版本说明。

**风险预案**　外部邮件服务不稳定时用本地 Resend API 模拟服务复现超时与重试，报告标明验证范围。恢复失败暂停发布，保留故障证据并回退到最近通过验收的版本。

安排 US-18 至 US-23，演示补派、通知、修订与验收。按 SRS 第 5 节逐项核对非功能需求，前两轮已有证据可复用并复测。

| Task | 交付结果 | 验收证据 |
| --- | --- | --- |
| ENG-14 | Resend API 适配、持久化待办和失败重试 | 模拟邮件服务中断后恢复，不重复派单，不在邮件中暴露匿名关系。 |
| ENG-15 | 数据库和作品卷联合备份恢复 | 从备份恢复后核对文件、回执、封存版本与修订关联。 |
| ENG-16 | 非功能验收和故障排查 | 逐项记录 NFC-01 至 NFC-06 的环境、数据、实测结果、失败判据及缺陷去向。 |
| ENG-23 | 投递租约、受理记录与恢复 | 验证失效租约回收、旧线程回写保护及超过幂等期限的人工核查。 |

**联调顺序**　沿用 M2 的同一批任务，先完成缺评统计与补派，再联调迟交与通知。修订工作区可基于已发布的意见并行开发，确认修订版本后接入差异对照。

<a id="component-12"></a>

### 5.1 C12 - 漏评补派

后端 `internal/review/reassignment` | 前端 `web/src/features/missing-reviews` | 任务 US-18、19 | 验收 AT-07

**接口**　`listMissingReviews`、`reassignReviewSlot`、`listReassignments`

管理页按作品展示目标份数、有效席位数、到期未完成数及补派历史。提交 expectedTaskId 与 replacementDueAt。候选人按现有负载从低到高选择，同负载用稳定规则排序。请求失败保留原列表，发生 409 时先刷新状态再决定是否重新提交。

入口为 `POST /api/review-slots/{slotId}/reassignments`，内部方法为 `Reassign(context.Context, Actor, ReassignCommand) (TaskView, error)`。

席位表示需要的一份评阅，任务表示一次指派，意见表示评阅内容。三个数量不能混用。按轮次、封存稿、席位序号唯一约束席位。同一席位至多一个有效结果，同一任务可以有多条意见。

1. 漏评查询只计已到期且没有有效结果的席位。操作者必须具备本作业的互评管理权限。
2. 按轮次、席位、任务的顺序加锁。复核当前任务是否等于 expectedTaskId、原任务是否到期、是否已有结果。若另一人已经补派，返回 409，前端刷新清单。
3. 排除作者、原评阅人和本稿已有的评阅人。无合格替补返回 409 NO_REPLACEMENT_CANDIDATE，保留原状态。新期限须晚于当前时间。
4. 同一事务内把原任务标为 replaced，插入替补任务、补派记录、通知待办和幂等结果。提交后投递器领取待办，发送失败保存原因，重试复用原待办。

<a id="component-13"></a>

### 5.2 C13 - 迟交处理

后端 `internal/review/late` | 前端 `web/src/features/late-feedback` | 任务 US-19 | 验收 IT-05

**接口**　`listLateFeedback`、`decideLateFeedback`

**队列与并发。** listLateFeedback 只返回有权管理的作业。原任务已被替换时，提交的意见进入 late_pending，不恢复原任务。管理页同时显示待处理意见和当前有效结果。decideLateFeedback 携带 decision 与 expectedEffectiveFeedbackId。若替补已提交导致结果变化，返回 409，让操作者重新核对。

| 当前状态 | 操作 | 持久化结果 |
| --- | --- | --- |
| late_pending | 舍弃 | 转 late_discarded，记录操作人、时间，不改变有效结果。 |
| late_pending | 经授权采纳 | 转 late_accepted，原子更新唯一结果，按发布时间决定是否立即对作者可见。 |
| 已裁决 | 重复或相反决定 | 同键同参重放原结果，冲突请求拒绝，不再次改变计数。 |

被替换者迟交时保存 late_pending，不自动计数。有效评阅到达时在同一席位锁下选定唯一结果。已存在替补结果时是否允许改采迟交，沿用概要设计待决项，规则批准前不得自动覆盖。

**迟交裁决**　按现有契约，管理端提交 expectedEffectiveFeedbackId。服务端锁席位并比较当前结果。若已变化则拒绝并刷新。仅允许处置 late_pending。舍弃时记录决定和操作者。采纳时在同一事务内切换有效结果，并保留旧意见、原讨论和修订回应。旧公开意见标注 isEffective=false，新结果到达发布时间后才对作者可见。这项规则需在正式评审时确认。

<a id="component-14"></a>

### 5.3 C14 - Resend 邮件通知

后端 `internal/notification` | 前端 `web/src/features/notification-status` | 任务 ENG-14 | 验收 IT-06、NFC-06

**接口**　`getNotificationDelivery`、`retryNotificationDelivery`

管理页只通过 getNotificationDelivery 和 retryNotificationDelivery 操作投递待办。接口按补派编号查询，返回状态、尝试次数和脱敏错误。重试入口检查互评管理权限，不能通过输入其他收件地址转发邮件。

仅在补派提交成功后发送提醒。浏览器只访问研改后端，不能获得服务密钥。通过 Go 的 net/http 实现 ResendSender，业务层依赖以下接口，测试时替换为本地模拟实现。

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

接口依据：[Resend 发送邮件](https://resend.com/docs/api-reference/emails/send-email) / [幂等键有效期与重试](https://resend.com/docs/dashboard/emails/idempotency-keys)。重试间隔和租约长度是项目初始配置。

<a id="component-15"></a>

### 5.4 C15 - 修订回应

后端 `internal/revision` | 前端 `web/src/features/revision-editor` | 任务 US-20、21 | 验收 AT-08

**接口**　`uploadRevisionDraft`、`saveRevisionResponse`、`submitRevision`

修订编辑器先加载封存稿和已公开意见，再选择或新建草稿。前端以修订版本 ID 和意见 ID 为组合键保存编辑状态。作者换文件后重新确认位置，不能直接把旧坐标复制到新版本。提交前列出未回应意见，按契约提示但不自动阻止提交。重复确认同一草稿返回原提交结果。

| 内部方法 | 校验与写入 | 返回给页面 |
| --- | --- | --- |
| UploadDraft | 作者本人、已封存、修订期开放。先校验文件再新增 work_versions 和 revision_versions，绑定 base_sealed_version_id。 | 201、草稿 ID 和文件元数据。换文件新建草稿，原回应不自动复制。 |
| SaveResponse | 锁定草稿，核对意见已发布且属于同一封存稿。按 revision_version_id + feedback_id 唯一键更新回应及定位。 | 200、当版回应。已提交版本不可修改，重复保存不增加条目。 |
| SubmitRevision | 锁提交记录及草稿，复核修订窗口、文件存在性、意见归属及位置。分配正式版本号，冻结文件和回应。 | 200、修订编号及 unansweredFeedbackIds。失败保留原有效修订稿。 |

回应采用 accepted、partial 或 not_adopted。所有回应必须有理由。采纳或部分采纳时校验位置在当前修订文件中，原段删除时记录删除说明，未采纳可仅写理由。定位从 1 开始，原评语的位置始终属于封存初稿。

<a id="component-16"></a>

### 5.5 C16 - 版本对照

后端 `internal/revision/comparison` | 前端 `web/src/features/comparison` | 任务 US-22、23 | 验收 AT-09、IT-07

**接口**　`listRevisionVersions`、`getRevisionDetail`、`compareRevision`

**查询。** listRevisionVersions 对作者返回本人可见版本，对有权教学人员只返回已提交版本。getRevisionDetail 加载该版回应，原文定位取自封存稿。compareRevision 要求 baseVersionId 等于该提交的封存版本，拒绝跨作品组合。

**差异计算。** 读取双方不可变文件，文本统一换行符后按行计算增删变化，再将相邻的删除与插入合并显示为修改。分别保留两侧起止行号，定位坐标仍按原文件解释。PDF 返回双栏预览，其他格式提供授权文件和人工定位。文件读取失败返回 503，不能把失败解释为无变化。

| 内部方法 | 校验与写入 | 返回给页面 |
| --- | --- | --- |
| CompareRevision | 校验访问者权限、同一提交关系和基准版本。读取双方文件后计算差异。 | 文本返回增改删，PDF 并排，其他格式返回文件及定位。文件不可读返回 503。 |

**页面状态**　修订工作区以 revisionVersionId 区分缓存。切换版本时先取消上一请求或丢弃过期响应，再加载当前文件、回应和位置。保存失败保留编辑内容。教师与获授权助教仅读已提交版本，评阅人不得读取修订稿。私有讨论单独鉴权。最终采纳判断由教师作出，系统不因作者保留原方案自动判为失败。

### 5.6 M3 联调路径

在 M2 保留的缺评席位上执行补派，模拟 Resend 已接受但响应丢失，重试后核对请求键、待办和站内任务均未重复。让原评阅人迟交并检查有效数。作者对一条意见标记部分采纳、对另一条保留原文，提交两版修订。教师切换对照后检查每版处理理由与位置。对应 AT-07 至 AT-09 和 NFC-06。

本轮测试步骤与通过条件见 [M3 验收与集成检查](test-plan.md#m3)。

<a id="review"></a>

## 6. 详细设计评审与迭代计划确认

每个构件的合并请求应能说明调用入口、权限条件、写入范围和失败后的可观察结果。只完成页面、只返回模拟响应或仅通过健康检查都不算构件交付。跨轮交接用演示数据脚本重建，禁止用手工修改数据库替代前序业务步骤。

对照[测试计划](test-plan.md)检查封存竞争、错误重放、重复发布、补派迟交和邮件恢复。正式签字前须确认有效结果的物理表示、迟交采纳规则及恢复方案。未确认的决定不得当成已批准需求。

| 评审对象 | 提交人 | 评审人及日期 | 结论与签字 | 整改证据 |
| --- | --- | --- | --- | --- |
| 第 7 课详细设计 v1.0 与迭代可行性 | 郭芷烟 | 待课堂评审 | 待签字 | [跟踪任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125) |

<a id="routes"></a>

## 附录 - 现有接口的首轮实现归属

按 OpenAPI operationId 定位处理函数。M1 的文件读取先支持本人，后两轮增加任务与修订授权。

| 迭代与构件 | 用途 | operationId | 方法与路径 |
| --- | --- | --- | --- |
| M1 / [C03](#component-03) | 查看本班已发布作业列表（UC-03） | `listCourseAssignments` | `GET /api/courses/{courseId}/assignments` |
| M1 / [C03](#component-03) | 创建作业草稿（UC-01 前置） | `createAssignmentDraft` | `POST /api/courses/{courseId}/assignments` |
| M1 / [C03](#component-03) | 查看作业当前要求（UC-03） | `getAssignment` | `GET /api/assignments/{assignmentId}` |
| M1 / [C03](#component-03) | 保存作业草稿（整体替换，UC-01 前置） | `saveAssignmentDraft` | `PUT /api/assignments/{assignmentId}` |
| M1 / [C03](#component-03) | 发布作业（UC-01） | `publishAssignment` | `POST /api/assignments/{assignmentId}/publish` |
| M1 / [C03](#component-03) | 查看要求版本历史（UC-02） | `listAssignmentRevisions` | `GET /api/assignments/{assignmentId}/revisions` |
| M1 / [C03](#component-03) | 更正已发布要求（UC-02） | `reviseAssignment` | `POST /api/assignments/{assignmentId}/revisions` |
| M1 / [C06](#component-06) | 首次提交作品（UC-04） | `submitWork` | `POST /api/assignments/{assignmentId}/submissions` |
| M1 / [C06](#component-06) | 替换已提交作品（UC-05） | `replaceWorkVersion` | `POST /api/submissions/{submissionId}/versions` |
| M1 / [C06](#component-06) | 查看本人提交的历史版本（UC-05、UC-06） | `listSubmissionVersions` | `GET /api/submissions/{submissionId}/versions` |
| M1 / [C06](#component-06) | 核对本人提交回执（UC-06） | `getMySubmissionReceipt` | `GET /api/assignments/{assignmentId}/submissions/me` |
| M1 / [C04](#component-04) | 查看问题列表（UC-07、UC-08） | `listQuestions` | `GET /api/assignments/{assignmentId}/questions` |
| M1 / [C04](#component-04) | 提交作业疑问（UC-07） | `createQuestion` | `POST /api/assignments/{assignmentId}/questions` |
| M1 / [C04](#component-04) | 设置问题是否向同学公开（UC-07） | `updateQuestionVisibility` | `PATCH /api/questions/{questionId}/visibility` |
| M1 / [C04](#component-04) | 发布统一答复（UC-08） | `publishAnswer` | `POST /api/questions/{questionId}/answers` |
| M1 / [C04](#component-04) | 查看可见统一答复（UC-09） | `listVisibleAnswers` | `GET /api/assignments/{assignmentId}/answers` |
| M1 / [C04](#component-04) | 通过直链查看单条答复（UC-09） | `getAnswer` | `GET /api/answers/{answerId}` |
| M1 至 M3 / [C05](#component-05) | 鉴权读取作品文件 | `readAuthorizedWorkFile` | `GET /api/work-versions/{versionId}/file` |
| M2 / [C07](#component-07) | 设置人数与期限并检查 | `checkReviewCount` | `PUT /api/assignments/{assignmentId}/review-check` |
| M2 / [C07](#component-07) | 整批分配并发布互评 | `publishReviewRound` | `POST /api/assignments/{assignmentId}/review-publication` |
| M2 / [C08](#component-08) | 查看本人任务 | `listMyReviewTasks` | `GET /api/assignments/{assignmentId}/review-tasks/me` |
| M2 / [C08](#component-08) | 查看本人匿名任务详情 | `getMyReviewTask` | `GET /api/review-tasks/{taskId}` |
| M2 / [C11](#component-11) | 核对身份并留审计 | `queryReviewIdentity` | `POST /api/assignments/{assignmentId}/review-identity-queries` |
| M2 / [C09](#component-09) | 提交评语 | `submitReviewFeedback` | `POST /api/review-tasks/{taskId}/feedback` |
| M2 / [C09](#component-09) | 查看按维度和位置组织的反馈 | `listAuthorFeedback` | `GET /api/submissions/{submissionId}/feedback` |
| M2 / [C09](#component-09) | 查看反馈及封存定位 | `getFeedback` | `GET /api/feedback/{feedbackId}` |
| M2 / [C10](#component-10) | 查看私有评语讨论 | `listFeedbackMessages` | `GET /api/feedback/{feedbackId}/messages` |
| M2 / [C10](#component-10) | 追问或回复 | `postFeedbackMessage` | `POST /api/feedback/{feedbackId}/messages` |
| M3 / [C12](#component-12) | 查看漏评清单 | `listMissingReviews` | `GET /api/assignments/{assignmentId}/missing-reviews` |
| M3 / [C12](#component-12) | 为缺评席位补派 | `reassignReviewSlot` | `POST /api/review-slots/{slotId}/reassignments` |
| M3 / [C12](#component-12) | 查看补派历史 | `listReassignments` | `GET /api/review-slots/{slotId}/reassignments` |
| M3 / [C13](#component-13) | 查看待处理迟交意见 | `listLateFeedback` | `GET /api/assignments/{assignmentId}/late-feedback` |
| M3 / [C13](#component-13) | 采纳或舍弃迟交 | `decideLateFeedback` | `PUT /api/feedback/{feedbackId}/late-decision` |
| M3 / [C14](#component-14) | 查看邮件投递状态 | `getNotificationDelivery` | `GET /api/reassignments/{reassignmentId}/notification` |
| M3 / [C14](#component-14) | 重试原邮件待办 | `retryNotificationDelivery` | `POST /api/reassignments/{reassignmentId}/notification-retry` |
| M3 / [C15](#component-15) | 上传独立修订草稿 | `uploadRevisionDraft` | `POST /api/submissions/{submissionId}/revision-drafts` |
| M3 / [C15](#component-15) | 保存本版反馈回应 | `saveRevisionResponse` | `PUT /api/revision-versions/{revisionVersionId}/responses/{feedbackId}` |
| M3 / [C15](#component-15) | 确认提交修订稿 | `submitRevision` | `POST /api/revision-versions/{revisionVersionId}/submit` |
| M3 / [C16](#component-16) | 列出可选修订版本 | `listRevisionVersions` | `GET /api/submissions/{submissionId}/revision-versions` |
| M3 / [C16](#component-16) | 按所选版本核对修订 | `getRevisionDetail` | `GET /api/revision-versions/{revisionVersionId}` |
| M3 / [C16](#component-16) | 对照封存初稿与指定修订版 | `compareRevision` | `GET /api/revision-versions/{revisionVersionId}/comparison` |
