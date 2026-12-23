# 研改 - 课程任务与交付物对照

[文档中心](README.md) / [课程周计划](course-plan.md) / [图件索引](figures.md)

按教师每课的课前准备、课后提交物和 GitHub 检查点整理。目录编号表示交付阶段。同一成果跨课完善时沿用一份文件，评审结论写入对应规约或链接评审记录。

| 课次 | 主要成果 | 检查时还需核对 |
| --- | --- | --- |
| 1 项目需求调研 | [调研计划](01-research/research-plan.md)、[团队角色](../README.md) | 选题 Issue、仓库分支保护和人员分工 |
| 2 需求调研讨论 | [报告](01-research/reports/)、[访谈纪要](01-research/interviews/)、[用户故事及验收标准](01-research/user-stories.md) | 故事 Issue 是否分配到人，逐条核对 Given、When、Then |
| 3 讲解项目需求 | [SRS](02-requirements/SRS.md)、[用例图](02-requirements/use-cases/)、[需求矩阵](02-requirements/requirements-traceability.md)、[变更记录](02-requirements/requirements-changelog.md) | SRS Release、变更 Issue 与 PR |
| 4 分析建模讨论 | [建模计划](03-analysis/analysis-plan.md)、[模型源文件及 PNG](03-analysis/models/) | 类图、顺序图、状态图的提交与评审 |
| 5 讲解需求分析 | [需求分析规约](03-analysis/analysis-specification.md)、[分析矩阵](03-analysis/analysis-traceability.md) | 正式评审签字和从需求到模型元素的追溯 |
| 6 项目设计建模 | [概要设计规约](04-high-level-design/high-level-design.md)、[API 契约](04-high-level-design/api/openapi.yaml)、[ADR](04-high-level-design/architecture-decisions.md) | 规约签字、设计 PR、架构图及 ER 图 |
| 7 讲解设计建模 | [详细设计](05-detailed-design/detailed-design.md)、[部署图](05-detailed-design/deployment/deployment.png)、[迭代计划](05-detailed-design/detailed-design.md#plan)、[测试计划](05-detailed-design/test-plan.md) | 至少两个核心构件、评审签字、至少两个 Milestone、测试计划 |
| 8 DevOps 迭代 | [研发流程与运行手册](06-devops/)、[迭代记录](06-devops/iterations/)、[交付证据](06-devops/delivery/) | CI、首个可运行版本 Tag、各增量 Release 与答辩演示 |

第 3 课的矩阵 v0 和第 5 课的矩阵 v1 表示追溯范围逐步扩大。前者关联需求和用例，后者继续追踪到模型元素。文件页首的 v1.0 表示各自定稿版本。
