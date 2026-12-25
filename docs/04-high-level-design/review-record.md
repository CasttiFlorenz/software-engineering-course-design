# 概要设计与架构决策评审单

**评审对象**　[概要设计规约](high-level-design.md)、[架构决策记录](architecture-decisions.md)、[数据模型](database/)和[接口契约](api/openapi.yaml)。

**评审方式**　GitHub Pull Request。时间按北京时间记录，统计至 main 合并 #127。下表按 Review 提交时间排序，跨阶段 PR 只列本阶段涉及的内容。

## 评审记录

| 评审时间 | 提交物及主要内容 | 评审人 | 评审结果 | 评审依据 |
| --- | --- | --- | --- | --- |
| 2026-11-25 22:28 | **技术选型说明与工程基础**<br>说明浏览器前端、Go 后端和 PostgreSQL 的分工，提交容器配置、反向代理和服务健康检查等工程基础文件。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#7](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/7) |
| 2026-12-15 10:05 | **课程、作业与提交接口契约**<br>用 OpenAPI 描述作业发布与更正、学生交稿和换稿、查询回执、提问与答复等操作的请求参数、响应及错误条件。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#110](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/110) |
| 2026-12-15 10:06 | **互评与修订接口契约及总入口**<br>定义任务发布、匿名评阅、讨论、补派、通知和修订对照等接口，并通过统一入口组织两份接口分卷。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#112](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/112) |
| 2026-12-15 10:15 | **课程、作业与提交数据模型初稿**<br>描述课程成员、作业要求、问答权限、作品版本和回执的关联。初审要求进一步细化实体关系图并提交可编辑图源与图片。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 要求修改 | [#111](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/111) |
| 2026-12-15 10:16 | **互评与修订数据模型初稿**<br>描述评阅轮次、席位、任务、反馈及修订回应之间的关系。初审要求细化实体关系图，待另一份数据模型完成后再汇总。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 要求修改 | [#109](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) |
| 2026-12-17 13:28 | **课程与作业数据模型复审稿**<br>提交课程与作业要求、问答与可见范围、交稿与回执三张独立实体关系图，配齐 Draw.io 源文件和 PNG，并更新数据字典。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 复审通过 | [#111](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/111) |
| 2026-12-18 14:04 | **互评与修订数据模型复审稿**<br>更新互评与修订数据字典及数据库关系设计稿。本次合并以文字设计为主，互评分图和总图的可编辑文件见第 114 号合并请求。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 复审通过 | [#109](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) |
| 2026-12-18 14:10 | **概要设计规约、架构决策和数据库总图**<br>汇总系统边界、业务构件、协作方式与技术架构，说明选型理由及备选方案，补入数据库总图、互评分配图和反馈修订图。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#114](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/114) |
| 2026-12-25 13:07 | **架构与数据库图件修订**<br>更新构件划分和协作图，明确评阅席位由任务管理统一维护。重绘数据库总图和五张分图，同步更新图源、规约正文与架构决策记录。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#127](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/127) |

## 评审结论与跟进

7 个相关 PR 有明确的批准记录，均已合并。[概要设计规约第 6 节](high-level-design.md#section-6) 中的迟交意见采纳、文件匿名处理和恢复策略仍待讨论。PR 合并未改变这些事项的状态。

- [#111](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/111) 和 [#109](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) 的初审均要求细化 ER 图，改用专业绘图工具并提交可编辑源文件及 PNG。两次复审均获批准。
- [#111](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/111) 提交课程与作业相关分图。[#109](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/109) 的合并差异主要为数据模型文档，互评分图与总图的 Draw.io 源文件和 PNG 见 [#114](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/114)。

批准记录仅对应当次 PR 的变更范围，不代替课堂评审签字。
