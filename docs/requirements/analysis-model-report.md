# 研改需求分析规约

本周在 [SRS v1.0](../requirements/SRS.md) 和[分析建模计划](../work-plans/analysis-modeling-plan.md)基础上定稿分析模型。各成员整理原有图件，补齐对应章节，并在[分析模型追溯矩阵](analysis-model-traceability.md)核对具体模型元素。

## 1. 本周分工与提交

| 负责人 | 负责章节 | 本周交付 |
| --- | --- | --- |
| 赵睿妍 | CL-01、CL-02 | 整理分图与 CRC 卡，补写说明和追溯，向赵晨瑞确认共有类及跨模块关系 |
| 赵晨瑞 | CL-03、CL-04 | 先整理互评与修订类图，再合入赵睿妍的 CL-01、CL-02，导出总类图并补齐说明和追溯 |
| 郭芷烟 | SQ-01 至 SQ-04 | 核对交互及异常分支，补写说明和追溯 |
| 于恩熙 | SQ-05 至 SQ-09 | 核对交互及异常分支，补写说明和追溯 |
| 张子原 | ST-01 至 ST-04 | 核对状态转换及边界条件，补写说明和追溯 |

每人修改自己负责的小节和矩阵中的对应模型项。图件改动时，在 `docs/models/` 同一个 PR 提交 `.puml` 和同名 `.png`，并关联个人 Issue。每节至少写出一条「用户故事 → 功能需求 → 用例 → 具体模型元素」链。涉及匿名、访问权限等规则时，补上相关 NFR 或 NFC 链接。

## 2. 类图

| 字段 | 填写内容 |
| --- | --- |
| 负责人 | 确认该小节的维护人。 |
| 依据 | 保留对应的 SRS 用例链接，新增覆盖范围时补充链接。 |
| 图件 | 核对图源及同名 PNG，改图后重新导出。 |
| 关键类及职责 | 列出图中核心类及每个类承担的业务职责。 |
| 关联、多重性及其业务含义 | 写出两端类名、关联和数量约束，例如一项作业关联多个要求版本。 |
| 跨模块关系与 SRS 约束 | 说明本图与其他模块共享或引用的类，以及对应的业务约束。 |
| 追溯说明 | 按矩阵中的用例和具体模型元素核对故事、需求和图的一致性。 |

### CL-01 课程、作业与评价规则

- **负责人** 赵睿妍
- **依据** [UC-01](../requirements/SRS.md#uc-01)、[UC-02](../requirements/SRS.md#uc-02)、[UC-03](../requirements/SRS.md#uc-03)
- **图件** [PlantUML](../models/class-cl-01.puml) / [PNG](../models/class-cl-01.png)

![CL-01 模型图](../models/class-cl-01.png)

- **关键类及职责** 待负责人补充
- **关联、多重性及其业务含义** 待负责人补充
- **跨模块关系与 SRS 约束** 待负责人补充
- **追溯说明** [按用例核对 CL-01 的用户故事、需求与模型元素](analysis-model-traceability.md)

### CL-02 提交与作业问答

- **负责人** 赵睿妍
- **依据** [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06)、[UC-07](../requirements/SRS.md#uc-07)、[UC-08](../requirements/SRS.md#uc-08)、[UC-09](../requirements/SRS.md#uc-09)
- **图件** [PlantUML](../models/class-cl-02.puml) / [PNG](../models/class-cl-02.png)

![CL-02 模型图](../models/class-cl-02.png)

- **关键类及职责** 待负责人补充
- **关联、多重性及其业务含义** 待负责人补充
- **跨模块关系与 SRS 约束** 待负责人补充
- **追溯说明** [按用例核对 CL-02 的用户故事、需求与模型元素](analysis-model-traceability.md)

### CL-03 互评、反馈与补派

- **负责人** 赵晨瑞
- **依据** [UC-10](../requirements/SRS.md#uc-10)、[UC-11](../requirements/SRS.md#uc-11)、[UC-12](../requirements/SRS.md#uc-12)、[UC-13](../requirements/SRS.md#uc-13)、[UC-14](../requirements/SRS.md#uc-14)、[UC-15](../requirements/SRS.md#uc-15)、[UC-16](../requirements/SRS.md#uc-16)、[UC-17](../requirements/SRS.md#uc-17)、[UC-18](../requirements/SRS.md#uc-18)、[UC-19](../requirements/SRS.md#uc-19)
- **图件** [PlantUML](../models/class-cl-03.puml) / [PNG](../models/class-cl-03.png)

![CL-03 模型图](../models/class-cl-03.png)

- **关键类及职责** 待负责人补充
- **关联、多重性及其业务含义** 待负责人补充
- **跨模块关系与 SRS 约束** 待负责人补充
- **追溯说明** [按用例核对 CL-03 的用户故事、需求与模型元素](analysis-model-traceability.md)

### CL-04 修订验收与总类图

- **负责人** 赵晨瑞
- **依据** [UC-20](../requirements/SRS.md#uc-20)、[UC-21](../requirements/SRS.md#uc-21)、[UC-22](../requirements/SRS.md#uc-22)、[UC-23](../requirements/SRS.md#uc-23)
- **图件** [PlantUML](../models/analysis-class-diagram.puml) / [PNG](../models/analysis-class-diagram.png)

![CL-04 模型图](../models/analysis-class-diagram.png)

- **关键类及职责** 待负责人补充
- **关联、多重性及其业务含义** 待负责人补充
- **跨模块关系与 SRS 约束** 待负责人补充
- **追溯说明** [按用例核对 CL-04 的用户故事、需求与模型元素](analysis-model-traceability.md)

### 关键类 CRC 卡

赵睿妍和赵晨瑞各自为负责的关键类填写一行。类名与图中一致，职责写清这个类保存什么信息或承担什么业务判断，协作者逐个说明它在什么场景下提供什么信息或行为。

| 负责人 | 类（Class） | 职责（Responsibilities） | 协作者及分工（Collaborators） |
| --- | --- | --- | --- |
| 赵睿妍 | 作业、作业要求版本、提交记录、作品版本、作业问题、作业答复等，填写时逐类拆行 | 待补充 | 待补充 |
| 赵晨瑞 | 评阅席位、评阅任务、评阅意见、补派记录、修订版本、反馈回应等，填写时逐类拆行 | 待补充 | 待补充 |

**填写示例** 评阅席位负责记录一个评阅名额当前由哪个任务承担。与评阅任务协作时，席位关联原任务和替补任务，各任务分别记录评阅人及完成状态。

合并总类图前，两位负责人共同核对共有类（如作品版本），对齐类名、职责和关联。已有 CRC 卡可整理后填入本表。

## 3. 顺序图

| 字段 | 填写内容 |
| --- | --- |
| 负责人 | 确认该小节的维护人。 |
| 依据 | 保留对应的 SRS 用例链接，新增覆盖范围时补充链接。 |
| 图件 | 核对图源及同名 PNG，改图后重新导出。 |
| 触发条件和参与者 | 说明谁发起操作、从哪里进入、操作成立需要什么条件。 |
| 主要消息与返回结果 | 按图中顺序写关键消息、发送方、接收方和结果。 |
| 异常或替代分支与处理结果 | 对应图中的 alt 或 opt，说明条件和系统返回或数据状态。 |
| 追溯说明 | 按矩阵中的用例和具体模型元素核对故事、需求和图的一致性。 |

### SQ-01 提交作业疑问

- **负责人** 郭芷烟
- **依据** [UC-07](../requirements/SRS.md#uc-07)
- **图件** [PlantUML](../models/sq-01.puml) / [PNG](../models/sq-01.png)

![SQ-01 模型图](../models/sq-01.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-01 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-02 发布并查看统一答复

- **负责人** 郭芷烟
- **依据** [UC-08](../requirements/SRS.md#uc-08)、[UC-09](../requirements/SRS.md#uc-09)
- **图件** [PlantUML](../models/sq-02.puml) / [PNG](../models/sq-02.png)

![SQ-02 模型图](../models/sq-02.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-02 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-03 检查人数并发布互评

- **负责人** 郭芷烟
- **依据** [UC-10](../requirements/SRS.md#uc-10)、[UC-11](../requirements/SRS.md#uc-11)
- **图件** [PlantUML](../models/sq-03.puml) / [PNG](../models/sq-03.png)

![SQ-03 模型图](../models/sq-03.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-03 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-04 提交并查看定位反馈

- **负责人** 郭芷烟
- **依据** [UC-12](../requirements/SRS.md#uc-12)、[UC-14](../requirements/SRS.md#uc-14)、[UC-15](../requirements/SRS.md#uc-15)
- **图件** [PlantUML](../models/sq-04.puml) / [PNG](../models/sq-04.png)

![SQ-04 模型图](../models/sq-04.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-04 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-05 发布作业及学生查看要求

- **负责人** 于恩熙
- **依据** [UC-01](../requirements/SRS.md#uc-01)、[UC-03](../requirements/SRS.md#uc-03)
- **图件** [PlantUML](../models/sq-05.puml) / [PNG](../models/sq-05.png)

![SQ-05 模型图](../models/sq-05.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-05 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-06 提交、替换与核对回执

- **负责人** 于恩熙
- **依据** [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06)
- **图件** [PlantUML](../models/sq-06.puml) / [PNG](../models/sq-06.png)

![SQ-06 模型图](../models/sq-06.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-06 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-07 匿名追问与回复

- **负责人** 于恩熙
- **依据** [UC-16](../requirements/SRS.md#uc-16)、[UC-17](../requirements/SRS.md#uc-17)
- **图件** [PlantUML](../models/sq-07.puml) / [PNG](../models/sq-07.png)

![SQ-07 模型图](../models/sq-07.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-07 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-08 发现漏评与补派

- **负责人** 于恩熙
- **依据** [UC-18](../requirements/SRS.md#uc-18)、[UC-19](../requirements/SRS.md#uc-19)
- **图件** [PlantUML](../models/sq-08.puml) / [PNG](../models/sq-08.png)

![SQ-08 模型图](../models/sq-08.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-08 的用户故事、需求与模型元素](analysis-model-traceability.md)

### SQ-09 回应反馈、提交修订与对照验收

- **负责人** 于恩熙
- **依据** [UC-20](../requirements/SRS.md#uc-20)、[UC-21](../requirements/SRS.md#uc-21)、[UC-22](../requirements/SRS.md#uc-22)、[UC-23](../requirements/SRS.md#uc-23)
- **图件** [PlantUML](../models/sq-09.puml) / [PNG](../models/sq-09.png)

![SQ-09 模型图](../models/sq-09.png)

- **触发条件和参与者** 待负责人补充
- **主要消息与返回结果** 待负责人补充
- **异常或替代分支与处理结果** 待负责人补充
- **追溯说明** [按用例核对 SQ-09 的用户故事、需求与模型元素](analysis-model-traceability.md)

## 4. 状态图

| 字段 | 填写内容 |
| --- | --- |
| 负责人 | 确认该小节的维护人。 |
| 依据 | 保留对应的 SRS 用例链接，新增覆盖范围时补充链接。 |
| 图件 | 核对图源及同名 PNG，改图后重新导出。 |
| 建模对象及初始、结束条件 | 明确哪个业务对象在变化、从哪里开始、何时结束或离开本流程。 |
| 关键转换（事件、守卫条件、动作） | 按起始状态、触发事件、守卫、动作和目标状态写。 |
| 异常、重试权限或边界条件 | 说明失败、超时、重试时是否改变状态，以及所需权限。 |
| 追溯说明 | 按矩阵中的用例和具体模型元素核对故事、需求和图的一致性。 |

### ST-01 作品提交记录

- **负责人** 张子原
- **依据** [UC-04](../requirements/SRS.md#uc-04)、[UC-05](../requirements/SRS.md#uc-05)、[UC-06](../requirements/SRS.md#uc-06)
- **图件** [PlantUML](../models/st-01.puml) / [PNG](../models/st-01.png)

![ST-01 模型图](../models/st-01.png)

- **建模对象及初始、结束条件** 待负责人补充
- **关键转换（事件、守卫条件、动作）** 待负责人补充
- **异常、重试权限或边界条件** 待负责人补充
- **追溯说明** [按用例核对 ST-01 的用户故事、需求与模型元素](analysis-model-traceability.md)

### ST-02 作业问题

- **负责人** 张子原
- **依据** [UC-07](../requirements/SRS.md#uc-07)、[UC-08](../requirements/SRS.md#uc-08)
- **图件** [PlantUML](../models/st-02.puml) / [PNG](../models/st-02.png)

![ST-02 模型图](../models/st-02.png)

- **建模对象及初始、结束条件** 待负责人补充
- **关键转换（事件、守卫条件、动作）** 待负责人补充
- **异常、重试权限或边界条件** 待负责人补充
- **追溯说明** [按用例核对 ST-02 的用户故事、需求与模型元素](analysis-model-traceability.md)

### ST-03 评阅任务

- **负责人** 张子原
- **依据** [UC-11](../requirements/SRS.md#uc-11)、[UC-14](../requirements/SRS.md#uc-14)、[UC-18](../requirements/SRS.md#uc-18)、[UC-19](../requirements/SRS.md#uc-19)
- **图件** [PlantUML](../models/st-03.puml) / [PNG](../models/st-03.png)

![ST-03 模型图](../models/st-03.png)

- **建模对象及初始、结束条件** 待负责人补充
- **关键转换（事件、守卫条件、动作）** 待负责人补充
- **异常、重试权限或边界条件** 待负责人补充
- **追溯说明** [按用例核对 ST-03 的用户故事、需求与模型元素](analysis-model-traceability.md)

### ST-04 修订提交

- **负责人** 张子原
- **依据** [UC-20](../requirements/SRS.md#uc-20)、[UC-21](../requirements/SRS.md#uc-21)
- **图件** [PlantUML](../models/st-04.puml) / [PNG](../models/st-04.png)

![ST-04 模型图](../models/st-04.png)

- **建模对象及初始、结束条件** 待负责人补充
- **关键转换（事件、守卫条件、动作）** 待负责人补充
- **异常、重试权限或边界条件** 待负责人补充
- **追溯说明** [按用例核对 ST-04 的用户故事、需求与模型元素](analysis-model-traceability.md)

## 5. 联合核对与评审

类图组确认共有类命名和多重性。全组沿交稿封存、互评发布、漏评补派和修订验收核对三类图的一致性。确认矩阵能从用户故事跳转到 SRS 和模型说明，图源与 PNG 一致。

| 评审日期 | 参与人 | 发现与处理 | 结论 |
| --- | --- | --- | --- |
| 待填写 | 待填写 | 待填写 | 待填写 |
