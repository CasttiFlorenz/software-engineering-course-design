# 研改文档中心

[逐课任务与提交物对照](course-index.md) / [教学周计划](course-plan.md) / [文档变更记录](CHANGELOG.md)

| 课次 | 归档目录 | 主要内容 |
| --- | --- | --- |
| 1-2 | [01 调研与用户故事](01-research/) | 计划、访谈、报告和故事 |
| 3 | [02 需求规约](02-requirements/) | SRS、用例图、矩阵和版本记录 |
| 4-5 | [03 分析建模](03-analysis/) | 建模计划、分析规约、图源和矩阵 |
| 6 | [04 概要设计](04-high-level-design/) | 规约、架构、数据库、API 和 ADR |
| 7 | [05 详细设计与迭代准备](05-detailed-design/detailed-design.md) | 详细设计、部署图、迭代与测试计划、评审记录 |
| 8 | [06 DevOps 迭代](06-devops/) | 协作、开发环境、部署、回顾与交付 |

## 正式文档

[#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) 提出账号激活、邮箱验证与密码恢复修订。下表列出送审版本。批准、合入前继续执行 [#142 已批准规则](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142#issuecomment-8092002705)及已有环境修订。详见[变更记录](CHANGELOG.md#activation)。

| 文档 | 当前版本 | 状态 |
| --- | --- | --- |
| [用户故事清单](01-research/user-stories.md) | v1.2 | 待文档评审 |
| [软件需求规格说明书（SRS）](02-requirements/SRS.md) | v1.2 | 待文档评审 |
| [需求追溯矩阵](02-requirements/requirements-traceability.md) | v1.2 | 待文档评审 |
| [需求分析规约](03-analysis/analysis-specification.md) | v1.2 | 待文档评审 |
| [分析模型追溯矩阵](03-analysis/analysis-traceability.md) | v1.2 | 待文档评审 |
| [概要设计规约](04-high-level-design/high-level-design.md) | v1.3 | 待文档评审 |
| [架构决策记录（ADR）](04-high-level-design/architecture-decisions.md) | v1.0 | 定稿 |
| [详细设计规约与迭代计划](05-detailed-design/detailed-design.md) | v1.5 | 待文档评审，待课程签字 |
| [测试计划](05-detailed-design/test-plan.md) | v1.3 | 待文档评审，待执行 |

定稿标识对应本文档的内容基线，不代表软件发布或未决事项已获批准。图源和 PNG 随引用规约管理。需求与设计不同步时先登记差异，不自行改变业务规则。

## 过程材料与图件

[图件索引 - 65 组 PNG 与可编辑源文件](figures.md)

| 模块 | 说明与附件 |
| --- | --- |
| 调研与故事 | [调研报告](01-research/reports/) / [访谈纪要](01-research/interviews/) / [故事原稿](01-research/stories/sources/) |
| 需求 | [用例总图及分图](02-requirements/use-cases/) |
| 分析 | [类图与 CRC 卡](03-analysis/models/classes/) / [顺序图](03-analysis/models/sequence/) / [状态图](03-analysis/models/state/) |
| 架构 | [架构与模块说明](04-high-level-design/architecture/module-design.md) / [技术选型](04-high-level-design/architecture/technology-stack.md) / [架构图件](04-high-level-design/architecture/) |
| 数据库 | [课程、作业与提交](04-high-level-design/database/course-submission.md) / [互评与修订](04-high-level-design/database/review-revision.md) / [ER 图件](04-high-level-design/database/) |
| 构件活动 | [交稿、互评发布和补派裁决](figures.md#构件活动图) |
| 部署 | [部署图与源文件](05-detailed-design/deployment/) |
| 接口 | [OpenAPI 0.7.0](04-high-level-design/api/openapi.yaml) / [作业与提交 0.4.0](04-high-level-design/api/course-submission.yaml) / [账号与课程成员 0.4.0](04-high-level-design/api/identity.yaml) |

## 开发与交付

- [开发评审单](06-devops/review-record.md) / [课程评分核对表](05-detailed-design/grading-checklist.md)
- [开发过程与迭代约定](05-detailed-design/sop.md#process) / [Issue 与评审 SOP](05-detailed-design/sop.md#sop) / [Git 规范](../CONTRIBUTING.md)
- [文档变更记录](CHANGELOG.md) / [迭代交付清单](05-detailed-design/detailed-design.md#plan) / [逐课检查点](course-index.md)
- [调研报告](01-research/reports/) / [模型与图源](03-analysis/) / [接口契约](04-high-level-design/api/openapi.yaml)
- [开发环境](06-devops/operations/development.md) / [部署](06-devops/operations/deployment.md) / [测试](05-detailed-design/test-plan.md) / [交付证据](06-devops/delivery/)
