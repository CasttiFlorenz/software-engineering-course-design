# 需求规约与追溯评审单

**评审对象**　[需求规约](SRS.md)、[用例图](use-cases/)和[需求追溯矩阵](requirements-traceability.md)。

**评审方式**　GitHub Pull Request。时间按北京时间记录，统计至 main 合并 #127。下表按 Review 提交时间排序，跨阶段 PR 只列本阶段涉及的内容。

## 评审记录

| 评审时间 | 提交物及主要内容 | 评审人 | 评审结果 | 评审依据 |
| --- | --- | --- | --- | --- |
| 2026-11-26 16:40 | **软件需求规约初稿与用例完善计划**<br>将用户故事整理为功能需求、用例及非功能需求，列明每个用例的参与者、适用场景和后续补充责任。 | 赵晨瑞（[zcr324](https://github.com/zcr324)） | 通过 | [#55](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/55) |
| 2026-11-27 09:34 | **学生问答与互评发布的四张用例图（UC-07、09、10、11）**<br>说明学生如何选择提问身份、查看获准阅读的答复，以及教师或获授权助教如何检查人数、分配并发布互评任务。 | 赵晨瑞（[zcr324](https://github.com/zcr324)） | 通过 | [#58](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/58) |
| 2026-11-27 12:16 | **匿名评阅用例及验收条件初稿（UC-12**<br>至 15） 提交查看任务、核查身份、填写评语和查看反馈四个场景的规约文字及一份合并图源。该版随后撤回。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过，后撤回 | [#59](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/59) |
| 2026-11-27 13:33 | **匿名评阅初稿的回退记录**<br>撤销第 59 号合并请求带入的规约、合并图源和关联调研修改，为重新提交四张独立用例图保留变更记录。 | 赵晨瑞（[zcr324](https://github.com/zcr324)） | 通过回退 | [#60](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/60) |
| 2026-11-27 14:56 | **匿名评阅用例修订稿（UC-12**<br>至 15） 为四个场景分别提交图源和 PNG，将图片嵌入对应小节，并恢复匿名保护与访问控制的验收条件。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#61](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/61) |
| 2026-11-27 16:40 | **评语讨论与补派用例（UC-16**<br>至 19） 用四张图和场景说明描述作者追问、原评阅人匿名回复、教学人员查看漏评清单及补派任务的操作边界。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#63](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/63) |
| 2026-11-28 21:55 | **作业从发布到换稿的五个用例（UC-01**<br>至 05） 逐项说明教师发布和更正要求、学生查看当前要求、首次交稿和替换已交作品的正常流程及异常分支，并配独立用例图。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#64](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/64) |
| 2026-11-28 21:56 | **数据一致性验收方案（NFC-03）**<br>设计换稿后发布互评、教师与助教同时发布任务、同一缺评席位重复补派三个测试场景，检查系统是否使用正确的封存版本、是否重复创建评阅任务。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#66](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/66) |
| 2026-11-28 21:56 | **发布统一答复用例（UC-08）**<br>补充教师和获授权助教对作业问题作出统一答复、指定答复可见范围的操作过程及用例图。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#65](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/65) |
| 2026-12-03 14:54 | **交稿回执与修订验收用例（UC-06、20**<br>至 23） 补充学生核对回执、回应反馈、提交修订稿以及教师逐条验收和查看版本差异的五张用例图与文字说明。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#67](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/67) |
| 2026-12-04 10:09 | **需求规约定稿、总用例图与追溯矩阵**<br>汇总 23 个用例及其参与者，建立需求编号与用例之间的对应关系，便于核查每项需求是否有可执行的场景。 | 赵睿妍（[ruiyan15](https://github.com/ruiyan15)） | 通过 | [#68](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/68) |
| 2026-12-25 13:07 | **需求基线与图件归档**<br>将需求规约、用例图及可编辑源文件、追溯矩阵和变更记录归入需求目录，调整正文插图和跨文档引用。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#127](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/127) |

## 评审结论与跟进

12 个相关 PR 有明确的批准记录，均已合并。UC-12 至 UC-15 的首次提交 #59 经 #60 回退。#61 重新提交四张独立用例图及规约修改，后续以该次提交为基础。

批准记录仅对应当次 PR 的变更范围，不代替课堂评审签字。
