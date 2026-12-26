# 分析模型与追溯评审单

**评审对象**　[需求分析规约](analysis-specification.md)、[分析模型](models/)和[模型追溯矩阵](analysis-traceability.md)。

**评审方式**　GitHub Pull Request。时间按北京时间记录，统计至 main 合并 #127。下表按 Review 提交时间排序，跨阶段 PR 只列本阶段涉及的内容。

## 评审记录

| 评审时间 | 提交物及主要内容 | 评审人 | 评审结果 | 评审依据 |
| --- | --- | --- | --- | --- |
| 2026-12-04 10:10 | **分析建模计划**<br>按类图、顺序图和状态图分别列出需要描述的业务对象、交互场景和状态变化，明确图源与导出图片的交付范围。 | 赵睿妍（[ruiyan15](https://github.com/ruiyan15)） | 通过 | [#84](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/84) |
| 2026-12-04 13:49 | **互评业务类图与总类图初稿（CL-03）**<br>描述互评配置、评阅席位、任务、评语和补派记录之间的关系，配套提交类职责与协作者说明卡。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#87](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/87) |
| 2026-12-04 14:43 | **四类业务对象的状态图（ST-01**<br>至 04） 分别描述作品提交记录、作业问题、评阅任务和修订提交在用户操作或期限到达时如何改变状态。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#89](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/89) |
| 2026-12-05 19:37 | **作业发布到修订验收的五张顺序图（SQ-05**<br>至 09） 展示发布与查看作业、交稿与换稿、匿名讨论、漏评补派、修订与验收过程中各参与者和系统对象的调用次序。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#90](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/90) |
| 2026-12-06 17:49 | **问答、分配与反馈的四张顺序图（SQ-01**<br>至 04） 描述学生提问、教学人员统一答复、发布前人数检查和评阅意见定位四个场景中请求与返回的先后顺序。 | 赵睿妍（[ruiyan15](https://github.com/ruiyan15)） | 通过 | [#88](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/88) |
| 2026-12-07 09:29 | **课程与提交领域类图（CL-01、CL-02）**<br>说明课程成员、作业要求版本、评价维度、作品版本、回执和问答对象的关联，并用职责卡列出各类承担的操作。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#91](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/91) |
| 2026-12-08 14:53 | **需求分析规约与模型追溯矩阵初稿**<br>将类图、顺序图和状态图按模型类型汇入规约，建立从用户故事及用例到分析模型的查阅路径。 | 赵晨瑞（[zcr324](https://github.com/zcr324)） | 通过 | [#97](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/97) |
| 2026-12-08 23:33 | **顺序图修订与场景说明（SQ-05**<br>至 09） 将五组交互过程写入分析规约，细化补派后原评阅人迟交的处理分支，并同步图源、图片和追溯关系。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#99](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/99) |
| 2026-12-08 23:34 | **状态转换说明（ST-01**<br>至 04） 为四张状态图补充各状态的业务含义、触发事件及转换条件，说明对象何时可以进入下一状态。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#100](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/100) |
| 2026-12-08 23:34 | **总类图与互评领域模型修订（CL-03）**<br>整合课程、提交、互评和修订对象的关联，整理互评领域类图和职责卡，更新规约说明及模型追溯矩阵。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#98](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/98) |
| 2026-12-09 01:23 | **顺序图配套说明与追溯（SQ-01**<br>至 04） 为提问、统一答复、互评发布与反馈定位补充参与对象、主要消息和异常分支，关联相应需求与用例。 | 赵晨瑞（[zcr324](https://github.com/zcr324)） | 通过 | [#101](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/101) |
| 2026-12-10 15:53 | **课程与提交领域模型定稿（CL-01、CL-02）**<br>统一两张类图、类职责卡和规约中的对象命名与关联说明，补齐课程、作业、提交、回执及问答场景的追溯关系。 | 郭芷烟（[CasttiFlorenz](https://github.com/CasttiFlorenz)） | 通过 | [#102](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/102) |
| 2026-12-18 14:10 | **需求分析规约中的小组确认记录**<br>在规约末尾补入小组对需求分析规约和模型追溯矩阵的确认记录。本行评审人仅指批准这次文档修改的成员。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#114](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/114) |
| 2026-12-25 13:07 | **分析模型与规约归档**<br>将类图、顺序图、状态图及源文件分目录保存，更新分析规约中的图件引用和追溯矩阵链接。 | 于恩熙（[StellarX12](https://github.com/StellarX12)） | 通过 | [#127](https://github.com/CasttiFlorenz/software-engineering-course-design/pull/127) |

## 评审结论与跟进

14 个相关 PR 有明确的批准记录，均已合并。模型初稿和规约汇总分次提交。原规约中的全组确认记录与 GitHub 审批分别留存，不据此推定其他成员也在 GitHub 提交了批准。

批准记录仅对应当次 PR 的变更范围，不代替课堂评审签字。
