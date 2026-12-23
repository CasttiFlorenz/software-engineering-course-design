# 第 4 课项目分析建模计划

以 [SRS](../02-requirements/SRS.md) 为业务依据。课前准备可投屏的类图、顺序图和状态图草稿，类图先覆盖核心用例。课上按同一场景交叉核对三类图。课后修订图源，通过 PR 入库并更新 [需求追溯矩阵](../02-requirements/requirements-traceability.md)。

## 1. 分工与交付

五位成员各负责一种图。每行对应一条 Issue。类图所列分析类为最低覆盖范围，可按 SRS 增补。交付路径相对于仓库根目录。

### 类图

| 任务 | 负责人 | 关联用例 | 工作范围 | 交付文件 |
| --- | --- | --- | --- | --- |
| [CL-01] 设计课程、作业和评价规则相关类 | 赵睿妍 | UC-01–03 | 至少包括课程、课程成员、作业、作业要求版本、评价维度等。标注作业与要求版本、评价维度的关联和多重性，说明发布与更正分别由哪个类承担。 | `docs/03-analysis/models/classes/class-cl-01.puml` 和 `docs/03-analysis/models/classes/class-cl-01.png` |
| [CL-02] 设计提交和作业问答相关类 | 赵睿妍 | UC-04–09 | 至少包括提交记录、作品版本、提交回执、作业问题、作业答复、答复可见范围等。区分当前提交、封存版本和后续修订，说明问题与答复各自的可见范围。 | `docs/03-analysis/models/classes/class-cl-02.puml` 和 `docs/03-analysis/models/classes/class-cl-02.png` |
| [CL-03] 设计互评分配、反馈和补派相关类 | 赵晨瑞 | UC-10–19 | 至少包括互评配置、评阅席位、评阅任务、评阅意见、原文定位、评语讨论、补派记录、通知投递记录等。画清席位与原任务、替补任务的关系，并约束反馈绑定封存稿。 | `docs/03-analysis/models/classes/class-cl-03.puml` 和 `docs/03-analysis/models/classes/class-cl-03.png` |
| [CL-04] 设计修订验收相关类并汇总总类图 | 赵晨瑞 | UC-20–23 | 至少包括修订版本、反馈回应、修订定位等。说明回应同时引用反馈与修订版本。整合两人的模型，统一命名、关系和多重性，合计至少 15 个有独立职责的分析类；和赵睿妍各补自己负责的关键类 CRC 卡。 | `docs/03-analysis/models/classes/analysis-class-diagram.puml` 和 `docs/03-analysis/models/classes/analysis-class-diagram.png` |

### 顺序图

| 任务 | 负责人 | 关联用例 | 工作范围 | 交付文件 |
| --- | --- | --- | --- | --- |
| [SQ-01] 提交作业疑问 | 郭芷烟 | UC-07 | 覆盖实名或匿名、校验成员资格和问答状态、生成待答复问题；关闭或空正文时拒绝。 | `docs/03-analysis/models/sequence/sq-01.puml` 和 `docs/03-analysis/models/sequence/sq-01.png` |
| [SQ-02] 发布并查看统一答复 | 郭芷烟 | UC-08、UC-09 | 覆盖教学人员设置可见范围、学生读取最新答复，以及名单外学生直接访问时的拒绝。 | `docs/03-analysis/models/sequence/sq-02.puml` 和 `docs/03-analysis/models/sequence/sq-02.png` |
| [SQ-03] 检查人数并发布互评 | 郭芷烟 | UC-10、UC-11 | 覆盖教师或授权助教调人数、发布时重新检查、整批发布；人数不足或保存失败时学生端无新增任务。 | `docs/03-analysis/models/sequence/sq-03.puml` 和 `docs/03-analysis/models/sequence/sq-03.png` |
| [SQ-04] 提交并查看定位反馈 | 郭芷烟 | UC-12、UC-14、UC-15 | 覆盖从本人任务打开匿名封存稿、提交有定位或整篇的反馈、发布后作者定位原稿；无有效任务或无效定位时给出处理结果。 | `docs/03-analysis/models/sequence/sq-04.puml` 和 `docs/03-analysis/models/sequence/sq-04.png` |
| [SQ-05] 发布作业及学生查看要求 | 于恩熙 | UC-01、UC-03 | 覆盖教师发布后学生看到当前要求版本，缺必填项时草稿保持原状。 | `docs/03-analysis/models/sequence/sq-05.puml` 和 `docs/03-analysis/models/sequence/sq-05.png` |
| [SQ-06] 提交、替换与核对回执 | 于恩熙 | UC-04–06 | 覆盖首次提交、截止前替换、查看回执与封存版本；保存失败或截止后保留原回执。 | `docs/03-analysis/models/sequence/sq-06.puml` 和 `docs/03-analysis/models/sequence/sq-06.png` |
| [SQ-07] 匿名追问与回复 | 于恩熙 | UC-16、UC-17 | 作者针对具体反馈追问，评阅人回复，无关学生访问被拒绝，关闭后不能继续写入。 | `docs/03-analysis/models/sequence/sq-07.puml` 和 `docs/03-analysis/models/sequence/sq-07.png` |
| [SQ-08] 发现漏评与补派 | 于恩熙 | UC-18、UC-19 | 覆盖筛出漏评、替换评阅席位、发送提醒；无替补和原评阅人迟交分别走异常分支。 | `docs/03-analysis/models/sequence/sq-08.puml` 和 `docs/03-analysis/models/sequence/sq-08.png` |
| [SQ-09] 回应反馈、提交修订与对照验收 | 于恩熙 | UC-20–23 | 覆盖记录采纳情况、提交独立修订版本、教师查看反馈与版本差异；原段删除、定位失效或无权限时给出对应处理。 | `docs/03-analysis/models/sequence/sq-09.puml` 和 `docs/03-analysis/models/sequence/sq-09.png` |

### 状态图

| 任务 | 负责人 | 关联用例 | 工作范围 | 交付文件 |
| --- | --- | --- | --- | --- |
| [ST-01] 作品提交记录状态图 | 张子原 | UC-04–06 | 区分未提交、已提交、已封存；截止前替换更新当前版本，失败保留旧稿，封存后修订走独立流程。 | `docs/03-analysis/models/state/st-01.puml` 和 `docs/03-analysis/models/state/st-01.png` |
| [ST-02] 作业问题状态图 | 张子原 | UC-07、UC-08 | 覆盖提交后待答复、答复后已答复与答复更正；实名、匿名和可见范围作为属性或条件处理。 | `docs/03-analysis/models/state/st-02.puml` 和 `docs/03-analysis/models/state/st-02.png` |
| [ST-03] 评阅任务状态图 | 张子原 | UC-11、UC-14、UC-18、UC-19 | 覆盖待评、完成、逾期、被替换；替补任务独立进入待评，原任务迟交的反馈进入待处理且不自动计数。 | `docs/03-analysis/models/state/st-03.puml` 和 `docs/03-analysis/models/state/st-03.png` |
| [ST-04] 修订提交状态图 | 张子原 | UC-20、UC-21 | 覆盖待提交、提交成功及失败重试，明确修订窗口关闭时的提交限制，以及新旧版本如何保留。 | `docs/03-analysis/models/state/st-04.puml` 和 `docs/03-analysis/models/state/st-04.png` |

## 2. 每种图画到什么程度

### 类图

1. 先从核心流程提炼对象。课前至少能沿「作业 → 提交记录 → 封存版本 → 评阅任务 → 评语 → 修订回应」讲完整个业务。课后再核对答疑、匿名讨论、漏评补派和通知是否遗漏。课程交付至少包含 15 个分析类，每个类要能说明自己承担的职责。
2. 每个类写业务名称、关键属性和行为。关系标注多重性，明确一条提交记录可以保留多个版本、评阅任务引用特定封存版本、修订回应关联具体评语和修订版本。
3. 为关键类整理 CRC 卡，记录类名、职责和协作者。课上能用这些职责解释顺序图中的协作。数据库字段、HTTP 路径和框架实现放到设计阶段。

### 顺序图

按分工表逐张建模，覆盖各 Issue 的正常流程及异常分支。

每张图标注 UC 编号，生命线使用已对齐的业务对象或角色名称。用 `alt` 表示正常和异常分支，画清操作结果何时返给用户。

### 状态图

按分工表分别建模作品提交记录、作业问题、评阅任务及修订提交。

转移标明「事件 [条件] / 动作」。任务状态和评语处理状态分别说明，便于检查迟交是否改变任务状态。

## 3. 组内如何对齐

1. **先对齐术语。** 类图组先给出核心对象名称、职责和关键关系。顺序图组及状态图负责人据此并行起草，发现新对象或规则冲突时交类图组统一核对。
2. **课前走查。** 先走 UC-05，确认类图能保存多个版本、顺序图写明替换结果、状态图覆盖成功和失败。再走 UC-11，确认任务引用封存稿、整批发布后进入待评、失败时学生端看不到新增任务。
3. **课上记反馈。** 记录其他组指出的类职责遗漏、异常路径缺失或顺序图与用例不符的问题，按图类型交回对应负责人。
4. **课后更新追溯。** 在矩阵增加「模型元素」列，按已完成的模型补链接。例如 `FR-11 ↔ UC-11 ↔ 评阅任务类、UC-11 顺序图、评阅任务状态图`。

## 4. 提交与完成标准

按图类型开三个 PR，分支可命名为 `docs/analysis-class-diagram`、`docs/analysis-sequence-diagrams`、`docs/analysis-state-diagrams`。同组成员合并各自的图源后，由一人统一提交该组 PR。每个 PR 关联已有任务 Issue，列出覆盖的 UC、修改文件、图源渲染结果及待确认规则。每张图将 `.puml` 图源与同名 `.png` 导出图一并提交到 `docs/03-analysis/`。修改图源后重新导出，确保两份文件一致。

- **课前完成**以三类图草稿均能展示、类图覆盖核心用例，以及组员能按一个用例讲通对象、交互和状态为准。
- **课后完成**以评审反馈已处理、图源已通过 PR 入库、追溯矩阵能从用例跳到对应模型为准。课程总要求中的至少三张活动图列入需求分析模型包，另行安排。
