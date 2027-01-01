# 研改文档变更记录

以合入主分支为生效点。定稿版本和软件发布版本分别管理。初次登记以 main 的 `577ef43` 为比较起点，合并前属于拟发布版本。

## M1 交稿、换稿与截止封存

[#136](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/136) - UC-04 至 UC-06、NFC-03、AT-02、IT-08。[作业与提交](04-high-level-design/api/course-submission.yaml) 0.3.0 → 0.4.0，[统一 OpenAPI](04-high-level-design/api/openapi.yaml) 0.6.0 → 0.7.0。

- 首交、换稿、当前回执和历史版本增加 `receiptId`。同一学生的同一份作业沿用提交编号，每次成功交稿有独立回执，重试返回原回执。统一入口改用本地提交接口定义。
- 核对 US-04 至 US-06、提交与封存活动图、概要设计数据模型及详细设计第 1.9 节。沿用已有回执表和封存版本引用，业务规则与表结构不变。
- 验证见 `cmd/db/submissions_test.go`。检查同键重试、并发换稿、失败回滚、越权读取与重复封存，浏览器核对回执及版本历史。

<a id="assignment-formats-permissions"></a>

## M1 作业格式与教师管理权限

[#134](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/134) · UC-01 至 UC-03、AT-01。[作业接口](04-high-level-design/api/course-submission.yaml) 0.2.0 → 0.3.0，[账号与课程成员](04-high-level-design/api/identity.yaml) 0.3.0 → 0.4.0，[统一 OpenAPI](04-high-level-design/api/openapi.yaml) 0.5.0 → 0.6.0。

草稿可以暂不选格式。发布或更正时须选择 PDF、TXT 或两者。旧草稿中的无效格式须先清除并保存。会话和个人资料按课程返回 `canManageAssignments`。仅有管理权限的本班教师可新建、编辑、发布和更正作业，所有本班教师均可查看已发布作业的历史版本。沿用现有课程成员字段，无需数据库迁移。

<a id="assignment-draft-version"></a>

## M1 作业草稿并发保护与发布时间

[#134](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/134) · UC-01 至 UC-03、AT-01。[概要设计 §4.1](04-high-level-design/high-level-design.md#L402) v1.2 → v1.3，[详细设计 §1.6](05-detailed-design/detailed-design.md#component-03) v1.4 → v1.5，[作业接口](04-high-level-design/api/course-submission.yaml) 0.1.0 → 0.2.0，[统一 OpenAPI](04-high-level-design/api/openapi.yaml) 0.4.0 → 0.5.0。作业管理的七个操作改用同目录契约。历史版本仍仅供本班教师查询。

教师保存或发布草稿时须传入读取时的 `X-Draft-Version`，防止旧窗口覆盖或发布未经核对的内容。客户端与服务端需同步更新。版本号保存在现有草稿 JSON 中，旧草稿按版本 1 读取，无需数据库迁移。作业详情从 V1 取首发信息，从当前版本取更新时间。

本地 PostgreSQL 集成测试连续两轮通过。并发保存仅一方成功，旧窗口发布返回 409，学生仍不可见。浏览器复测覆盖核对后发布、两次更正、教师历史与学生当前要求展示。独立评审和客户视角验收待完成。

<a id="assignment-answer-grants"></a>

## M1 按作业管理助教答疑授权

[#132](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/132) 的验收场景要求教师从页面操作。详细设计 §1.5 v1.3 → v1.4，说明页面入口、服务端校验及审计。OpenAPI 0.3.0 → 0.4.0，新增查询和设置作业答疑权的接口。迁移 000005 增加审计表，沿用现有答疑授权表。对应 IT-02 的自动测试覆盖越权请求、重复操作、撤权后重新核对及另一作业权限保留。答复发布页面的端到端验收随 #138 接入。

<a id="activation"></a>

## M1 账号激活与密码恢复（送审）

[变更申请 #168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) 由郭芷烟负责，指定张子原评审。关联 #133、#135 与 [#167 的评审意见](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/167#pullrequestreview-6545883973)。原规则允许改密后直接使用课程，已绑定成员又无法由教师重置，缺少自助恢复路径。

| 提交物 | 版本变化 | 调整与验证 |
| --- | --- | --- |
| [用户故事](01-research/user-stories.md)、[SRS](02-requirements/SRS.md)、[需求追溯](02-requirements/requirements-traceability.md) | v1.1 → v1.2 | 调整 UC-25 至 UC-28，增加 UC-29 和对应故事、功能与图件。检查已激活账号必有验证邮箱，未激活者不能读课程。 |
| [分析规约](03-analysis/analysis-specification.md)、[分析追溯](03-analysis/analysis-traceability.md) | v1.1 → v1.2 | 更新总类图、CL-01、SQ-10 至 SQ-12，增加 SQ-13、ST-05。核对验证码用途、状态迁移和临时密码重发权限。 |
| [概要设计](04-high-level-design/high-level-design.md)及[接口](04-high-level-design/api/identity.yaml) | v1.1 → v1.2，OpenAPI 0.2.0 → 0.3.0 | 调整总 ER 图、身份数据模型和会话响应，新增找回申请与确认接口。验证字段、引用及操作编号。 |
| [详细设计](05-detailed-design/detailed-design.md)、[测试计划](05-detailed-design/test-plan.md) | v1.2 → v1.3 | 规定受限会话、锁后取时、换绑双码和旧凭据撤销。按 AT-01、IT-01、IT-12、IT-13 检查正常、失败、重放和并发路径。 |

[送审 PR #169](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/169) 复审补充了待绑禁止改密和旧会话字段弃用计划。#133 沿用 #167 承担迁移与会话改造，#135 负责临时密码重发。本次仅提交文档和图件，不修改运行库。新流程由后续实现 PR 提供迁移、回退与运行证据。验收前不将设计用例标为通过。

<a id="ci-readiness"></a>

## M1 启动与持续集成 v1.1 → v1.2（待评审）

关联 [#129](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/129)，负责人郭芷烟，指定评审员张子原。原检查只能确认 HTTP 服务存活，数据库不可用时仍可能报告成功。

| 文件 | 变更与影响 | 验证方式 |
| --- | --- | --- |
| [详细设计](05-detailed-design/detailed-design.md#runtime) v1.1 → v1.2 | 将计划中的数据库连接和作品卷落实为启动前迁移和独占挂载。区分进程存活与依赖就绪，保留原有部署节点。 | 用空卷启动，复跑迁移，核对代理和私有目录读写。 |
| [测试计划](05-detailed-design/test-plan.md) v1.1 → v1.2 | 分支和 PR 均收集覆盖率。IT-08 分列环境与业务验收，避免把启动成功计作交稿封存通过。 | 检查失败断言与修复后的两次运行，复核断库及恢复时的响应和日志。 |

同步更新 README、技术选型说明、开发与部署手册及协作 SOP。用户操作、权限、业务模型和部署拓扑未变。[PR #163](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/163) 记录断言失败、修复和复测证据。

<a id="account-rules"></a>

## M1 账号与课程成员 v1.0 → v1.1（待文档评审）

**来源与状态**　[#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142) 已有[审批评论](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142#issuecomment-8092002705)。本次修订关联 [#128](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/128)、[#130](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/130)、[#135](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/135)、[#133](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/133)。文档负责人为赵睿妍（ruiyan15），指定评审员为赵晨瑞（zcr324）。规约和追溯统一送审，每张模型图单独提交图源与 PNG。指定评审员批准、检查通过且全部相关文档 PR 合入 main 后，在变更单登记生效版本及已合入的 PR，再同步原任务验收条件，解除对应阻塞。

| 送审范围 | 关联 PR |
| --- | --- |
| 规约、契约、追溯与版本 | [文档汇总 #143](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/143) |
| 需求用例 | [UC-24 #144](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/144)、[UC-25 #145](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/145)、[UC-26 #146](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/146)、[UC-27 #147](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/147)、[UC-28 #148](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/148)、[用例总图 #149](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/149) |
| 分析模型 | [CL-01 #150](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/150)、[CL-04 #151](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/151)、[SQ-10 #152](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/152)、[SQ-11 #153](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/153)、[SQ-12 #154](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/154)、[ST-05 #155](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/155) |
| 数据库设计 | [账号与课程关系 #156](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/156)、[ER 总图 #157](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/157) |

总类图 CL-04 引用 CL-01 的图源。复绘时应使用同一轮的 CL-01，合入时先处理 CL-01，再处理 CL-04。图件齐备后再合入规约与追溯。

**变更理由**　原有用例从已登录且拥有课程资格开始。首次使用、跨班复用账号、重置和换绑需要明确谁可以执行、凭据何时失效以及失败后保留什么数据。

| 文档与版本 | 修订内容与影响 |
| --- | --- |
| [用户故事](01-research/user-stories.md)、[SRS](02-requirements/SRS.md)、[需求矩阵](02-requirements/requirements-traceability.md) v1.0 → v1.1 | 保留前 23 组编号。以变更申请为来源新增 US、FR、UC-24 至 28，补充用例图及 NFC-02 访问控制。 |
| [分析规约](03-analysis/analysis-specification.md)、[分析矩阵](03-analysis/analysis-traceability.md) v1.0 → v1.1 | CL-01 与总类图区分账号和课程关系。SQ-10 至 12 说明成员维护、会话和邮箱确认，ST-05 列出会话权限与失效条件。 |
| [概要设计](04-high-level-design/high-level-design.md#identity) v1.0 → v1.1 | 增加账号、会话和邮箱验证请求 3 张表，更新 ER 总图、账号分图、数据字典和迁移约束。说明验证码与补派提醒各自的受理和失败处理。 |
| [OpenAPI](04-high-level-design/api/openapi.yaml) 0.1.0 → 0.2.0 | 新增[账号契约](04-high-level-design/api/identity.yaml)的 9 个路径、12 个操作，原有 41 个操作不变。 |
| [详细设计](05-detailed-design/detailed-design.md#component-01)、[测试计划](05-detailed-design/test-plan.md#m1-identity) v1.0 → v1.1 | 更新第 1.4、1.5、1.17、1.22 节和 M1 验收范围。IT-01、IT-12、IT-13 补充行级错误、跨课隔离、旧会话、模拟邮件及并发测试。 |

**核对范围**　文档检查覆盖[图件索引](figures.md)、源文件与 PNG、追溯关系、编号、链接及 OpenAPI 引用。统一契约按固定提交的同内容副本离线校验。数据库迁移、名单导入、认证授权、并发与邮件集成测试由实现任务执行，验收结论由客户视角成员独立记录。本次使用 AI 辅助起草文档、绘图和检查，人工评审与签字另行记录。

## 阶段评审单与开发评审记录

按 GitHub Review 整理 01 至 04 阶段的审批、撤回与复审。新增开发评审单，区分作者自检、人工 Review 和合并后验收。Issue lifecycle 根据前置任务、阻塞标记和 PR 事件更新状态；首次合入 main 会同步仓库标签。线上事件和人工决定仍需逐项核验。

## 开发与协作 SOP v1.0 → v1.1

按课程要求版本 2 增补人工决策、关键代码、模型单图评审及交付证据要求。新增独立需求变更申请，要求文档 PR 先评审合并再恢复开发。同步调整三类 Issue 表单与 PR 模板，增加评分对照表。已检查 YAML 结构，实际执行和人工签字按迭代记录。

## 课程设计文档定稿 v1.0

关联 [#125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)。概要设计、架构决策记录、详细设计与迭代计划、测试计划和协作 SOP 统一以 v1.0 提交。合并前使用的修订号仅用于追踪编辑过程。课堂评审、签字与实际测试结果分别记录。

- 概要设计更新构件划分、协作关系和六张英文 ER 图，同步可编辑源文件与 PNG。保留实体、属性和关系定义。
- 详细设计分别说明构件、部署和三轮里程碑，列出内部操作、输入输出、失败处理和 41 个 HTTP 操作。教师录入账号，不开放自主注册。
- 验收标准按用户可观察的结果描述，测试编号和操作步骤集中在测试计划。迭代交付与回顾合入详细设计第 3 章。
- 下列记录保留定稿前的修订依据与核对过程。

## 定稿前修订历史

## 详细设计 v1.3 → v1.4 与协作 SOP v1.1 → v1.2

详细设计规约直接展示架构图、协作图、活动图和部署图，合并三轮交付及回顾记录，保留独立测试计划。调整 SOP 的归档位置，避免重复维护。核对六张插图与三轮验收正文。关联 #125，尚未合并。

## 概要设计与详细设计 v1.2 → v1.3

- [概要设计](04-high-level-design/high-level-design.md) 的六张 ER 图统一使用英文表名，根据字段长度调整实体宽度，增大字号并压缩行间空白。核对字段、约束、关系两端与基数，数据定义不变。
- [详细设计](05-detailed-design/detailed-design.md#plan) 第 3 章及三轮记录仅保留阶段范围与验收条件。接口表移至第 1.22 节，保留原锚点，任务分工单独维护。核对 41 个接口及三轮里程碑链接。关联 [#125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)，尚未合并。

## 规约结构与 ER 图修订

关联 [任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)，本地修订，尚未合并。

- [概要设计](04-high-level-design/high-level-design.md) v1.1 → v1.2。从实体和关系定义重新生成六张 ER 图，采用“字段名 : 类型”表示属性，键标记置于右侧，约束单独分区，重新安排实体和关系路径。同步替换可编辑源文件与 PNG，比对字段、关系端点和基数，未改变数据定义。
- [详细设计](05-detailed-design/detailed-design.md) v1.1 → v1.2。将实现约定、部署和里程碑分章，补全输入、输出与内部协作，保留教师录入账号。复核构件锚点、三轮验收条件和 41 个接口的归属。
- [协作 SOP](05-detailed-design/sop.md) v1.0 → v1.1。修正独立测试计划与里程碑的引用。

## 构件设计与迭代计划 - v1.0 → v1.1

关联 [任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)。本次修订尚未合并，PR 链接在提审时补录。

- [概要设计规约](04-high-level-design/high-level-design.md#fig-2) 第 2.2、2.3 节替换构件划分图、协作图和源文件，说明业务分组与接口的映射，明确席位写入归属。系统语境图和技术架构图保持原样。
- [架构决策记录](04-high-level-design/architecture-decisions.md) v1.1 → v1.2。随图 2、图 3 更新 ADR-002、ADR-003，明确任务管理是席位的唯一写入方，补派与评阅均通过接口访问。
- [详细设计规约与迭代计划](05-detailed-design/detailed-design.md) 从构件编号索引改为按职责和接口定位，补充输入类型、行为、状态、事务边界、失败恢复与三张活动图。保留三轮各五天及原接口锚点。账号和邮箱扩展按变更方案列示，未改变已批准的 HTTP 契约。
- [测试计划](05-detailed-design/test-plan.md) 增加 IT-12 至 IT-15，覆盖成员与账号、邮箱验证、并发发布和修订切换。[迭代记录](06-devops/iterations/) 按轮列出交付和证据要求。核对图源、引用、操作归属及测试编号，运行结果在实际迭代时记录。

### 同版数据库图件调整

[概要设计规约](04-high-level-design/high-level-design.md) 中的 ER 总图及五张分图调整了实体布局、表头样式、间距和走线，便于从总图定位实体并在分图中查看字段。同步更新 draw.io 源文件和 PNG。逐项比对图元文字、关系两端及基数，数据模型保持不变。

## 第 7 课 - 详细设计规约与迭代计划 v1.0

[详细设计规约](05-detailed-design/detailed-design.md)与[测试计划](05-detailed-design/test-plan.md)分别以 v1.0 作为首次定稿版本，待课堂评审签字。测试计划单独成册，集中管理三轮测试场景、非功能判据和放行条件，规约保留里程碑验收标准。此前第 7 课详细设计相关条目中的 v1.1 至 v1.6 为内部修订编号，仅保留修改过程。三轮排期和验收标准不变。

## 第 7 课 - 详细设计规约与迭代计划 v1.5 → v1.6

为适应剩余开发时间，[M1](05-detailed-design/detailed-design.md#m1) 从十个工作日缩至五个，交稿演示提前至第 3 天。M2、M3 各前移五个工作日，总周期由 20 天缩至 15 个工作日。三轮交付范围和验收标准不变。关联[任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)。

## 第 7 课 - 详细设计规约与迭代计划 v1.4 → v1.5

- **排期**　原计划首轮五天同时完成基础设施与六个构件。调整为首周演示交稿、次周验收全流程，补充三轮交接数据和回顾要求，日期待课堂确认。
- **测试**　原放行条件未明确集成测试范围。按轮列出必测项，将 23 个用例对应到 9 组验收场景和构件，新增 IT-11 联合恢复，按 SRS 修正反馈处理选项和非功能判据。
- **核对依据**　[任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)、[SRS](02-requirements/SRS.md) 与[详细设计第 6 节](05-detailed-design/test-plan.md)。本次为计划核对，实测结果随迭代报告归档。

## 协作模板 - 文档差异与变更记录

Feature、Task 和 Bug 表单明确缺项、实现偏差与文档更正的处理方式。各任务负责人随 PR 提交测试代码并记录运行结果。保留执行要求供单独复制，PR 回填实测证据，无影响时说明核对范围及理由。

## 第 7 课 - 详细设计 v1.4 与团队 SOP v1.0

按课堂交付范围拆分文档。[详细设计规约](05-detailed-design/detailed-design.md)保留构件设计、部署图、里程碑、验收标准、测试计划、风险预案和评审记录。[团队 SOP](05-detailed-design/sop.md)独立维护过程模型、任务分配、提交与评审、版本管理、发布和回顾。ENG-01 与 ENG-17 移入 SOP，业务接口不变。

## 第 7 课 - v1.3 统一详细设计与开发规约

为便于按迭代核对实现与验收，将构件设计、工程任务、测试计划、协作 SOP 和提交规范合并到[同一份规约](05-detailed-design/detailed-design.md)。各轮验收场景移至对应构件之后，统一更新文档入口，并修正 SRS 性能测试证据的归档路径。业务范围和接口契约不变。

## 第 7 课 - v1.2 构件与基础设施补全

[任务 #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125) / 待评审合并

| 文档 | 版本 | 修改前后与理由 | 核查依据 |
| --- | --- | --- | --- |
| [详细设计](05-detailed-design/detailed-design.md) | v1.1 → v1.2 | 多个构件原来共用概述，现按 6、5、5 个构件分别说明代码位置、接口、数据和失败处理。 | C01 至 C16 与 41 个已有操作对应，新增接口和表单独列明。 |
| [迭代计划](05-detailed-design/detailed-design.md#plan) | v1.1 → v1.2 | 增加授权、前端公共层、调度、幂等、并发与投递恢复，防止基础能力无人实现。 | 逐轮链接构件和必测场景。 |
| [测试计划](05-detailed-design/test-plan.md) | v1.1 → v1.2 | 补充十项独立集成检查，覆盖越权、回滚、服务重启及投递竞争。 | IT-01 至 IT-10 待编码后执行。 |

## 第 7 课 - 按迭代细化构件并接入 Resend 设计

关联 [#125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)，待评审。以下为设计变更，不代表已部署。

| 文档 | 版本 | 原设计与调整理由 | 核对方式 |
| --- | --- | --- | --- |
| [详细设计与部署图](05-detailed-design/detailed-design.md) | v1.0 → v1.1 | 从两个独立构件扩展为三轮实施顺序，补齐页面、事务和接口归属。部署图采用 Resend HTTPS 连接。 | 核对 41 个既有操作，三项新增会话接口单列。 |
| [ADR-009](04-high-level-design/architecture-decisions.md#adr-009) | v1.0 → v1.1 | 通知供应商确定为 Resend，保留异步投递与持久化待办。 | 核对请求键有效期、消息 ID 和重试策略。 |
| [迭代计划](05-detailed-design/detailed-design.md#plan)、[测试计划](05-detailed-design/test-plan.md) | 各 v1.0 → v1.1 | 逐轮引用构件说明，邮件验证改用 HTTP 模拟服务。 | 设计超时、限流、重试和授权失败场景，待开发后实测。 |

## v1.0 - 首次统一文档基线

| 文档 | 修改前 | 修改后 | 理由 |
| --- | --- | --- | --- |
| [用户故事清单](01-research/user-stories.md) | 12 份调研故事，部分同时描述多个目标 | 拆为 US-01 至 US-23，只标 R 来源，后续关联由矩阵维护，保留[历史汇总](01-research/stories/archive/summary-12.md) | 使每个开发任务能独立验收，不改变 SRS 业务范围。 |
| [SRS](02-requirements/SRS.md) 与[需求追溯矩阵](02-requirements/requirements-traceability.md) | SRS 已为 v1.0，矩阵沿用阶段号 v0 | 保留 SRS 基线，矩阵统一为 v1.0，并更新交叉引用 | 统一文档入口，保留原有 FR、UC、NFR 与 NFC 编号。 |
| [需求分析规约](03-analysis/analysis-specification.md) 与[分析模型矩阵](03-analysis/analysis-traceability.md) | 只有 R 编号，分析矩阵标为 v1 | 补充 US 入口，支持从故事跳转到模型行并返回 | 避免拆分后丢失原调研证据。 |
| [概要设计](04-high-level-design/high-level-design.md)与 [ADR](04-high-level-design/architecture-decisions.md) | 规约与工作材料混排 | 两份正式文件定稿，架构说明、技术选型及两份数据模型归入过程材料 | 区分交付基线与设计依据。 |
| 图件和目录 | 图件集中在 models 和 design | 用例图归需求，类图、顺序图和状态图归分析，架构与 ER 图按领域配对归档 | 便于同步修改图源与 PNG。 |
| [协作 SOP](05-detailed-design/sop.md#sop) 与[迭代清单](05-detailed-design/detailed-design.md#plan) | 只有故事模板，里程碑偏重业务功能 | 增加三类表单、指定评审、版本规则与工程任务 | 使协作、测试、文档与部署可以共同验收。 |

文件迁移：`user-stories-summary.md` → `user-stories.md`，`traceability-matrix.md` → `requirements-traceability.md`，`analysis-model-report.md` → `analysis-specification.md`，`overview-design.md` → `high-level-design.md`，`adr/001-application-architecture.md` → `04-high-level-design/architecture-decisions.md`。SRS.md 保留文件名，移入 `02-requirements/`。

按第 1-8 课的交付要求分为六组，原 work-plans 中的阶段计划随规约归档。第 4-5 课共享 `03-analysis/models/`，第 6 课的规约、API 与 ADR 同组维护。详见[课程任务对照](course-index.md)。

## 第 7 课 - 开发准备 v1.0

关联 [DD-01 / #125](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/125)，待评审合并。

| 原有材料 | 本次更新 | 理由与验证 |
| --- | --- | --- |
| 概要设计与归档说明 | 新增[详细设计](05-detailed-design/detailed-design.md)和黑白部署图 | 明确两个核心构件的编码边界。对照 Compose、Nginx 和接口契约检查，保留评审项。 |
| 工程任务清单 | [迭代计划](05-detailed-design/detailed-design.md#plan)与[测试计划](05-detailed-design/test-plan.md)定稿 | 每轮关联场景、通过条件及失败处理。实际测试结果随迭代记录。 |
| 开发约定分散在根目录与第 06 组 | [开发规范](05-detailed-design/sop.md#sop)集中在第 05 组 | 在编码前明确协作要求，GitHub 模板和 CI 入口位置不变。 |

## 后续条目模板

复制到上方，按新到旧排列。每份受影响文档单列一行。尚未合并时填“待合并”，不得提前写成已发布。

```markdown
## 日期或迭代 - 变更主题

申请 Issue / 批准记录 / PR / 生效提交：

| 文档及章节 | 旧版 → 新版 | 修改前 | 修改后 | 修改理由 | 影响与验证证据 |
| --- | --- | --- | --- | --- | --- |
| 文档链接 | v1.0 → v1.1 | 旧规则 | 新规则 | 业务依据或缺陷 | 关联用例、图件和回归结果 |
```
