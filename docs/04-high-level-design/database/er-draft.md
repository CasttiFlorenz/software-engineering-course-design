# 研改 - 早期 ER 草图

> 历史材料。当前总图见[概要设计规约第 3 节](../high-level-design.md#section-3)。

| 分区 | 设计依据与表定义 |
| --- | --- |
| 课程、作业、提交及答疑（OD-02） | [CL-01](../../03-analysis/models/classes/class-cl-01.puml) - [CL-02](../../03-analysis/models/classes/class-cl-02.puml) - [Issue #104](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/104)。分图和数据字典待对齐，接口暂定见下节。 |
| 互评、补派与修订（OD-03） | [分表、约束与事务](review-revision.md) - [Issue #105](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/105) |

## 1. 总图

图内每条线表示一组外键引用，两张表之间的多条线表示不同角色或外键列。发布席位至少一个任务、补派必须生成一条通知待办等下限由事务保证。图中的表名与 OD-03 数据字典一致。课程、作业、提交及答疑部分以已合并的 CL-01、CL-02 为基础暂绘，待 OD-02 的主外键、名称和版本表示定稿后逐项对齐。

```mermaid
erDiagram
    direction TB
    courses ||--o{ course_members : has_members
    courses ||--o{ assignments : offers
    assignments ||--o{ assignment_requirement_versions : keeps_requirements
    assignment_requirement_versions ||--|{ evaluation_criteria : fixes_dimensions
    assignments ||--o{ submission_records : collects
    course_members ||--o{ submission_records : authors
    submission_records ||--o{ work_versions : stores_history
    work_versions o|--o| submission_records : is_current
    work_versions o|--o| submission_records : is_sealed
    work_versions ||--o| submission_receipts : has_receipt
    assignments ||--o| assignment_qa_spaces : provides_qa
    assignment_qa_spaces ||--o{ assignment_questions : contains
    course_members ||--o{ assignment_questions : asks
    assignment_questions ||--o{ assignment_answers : keeps_answers
    course_members ||--o{ assignment_answers : publishes
    assignment_answers o|--o| assignment_questions : is_current_answer
    assignment_answers ||--o{ answer_visibility_members : restricts_to
    course_members ||--o{ answer_visibility_members : can_read

    assignments ||--o| review_rounds : configures
    assignment_requirement_versions ||--o{ review_rounds : freezes_criteria
    review_rounds ||--o{ review_slots : creates_slots
    work_versions ||--o{ review_slots : is_reviewed
    review_slots ||--|{ review_tasks : keeps_task_history
    course_members ||--o{ review_tasks : reviews
    review_tasks ||--o{ review_feedback : submits
    evaluation_criteria ||--o{ review_feedback : rates_dimension
    course_members o|--o{ review_feedback : decides_late_feedback
    review_feedback ||--o| review_feedback_locations : locates_original
    review_slots ||--o| review_slot_results : counts_once
    review_feedback ||--o| review_slot_results : is_selected
    review_feedback ||--o{ review_discussion_messages : groups_messages
    course_members ||--o{ review_discussion_messages : sends
    review_discussion_messages o|--o{ review_discussion_messages : replies_to
    review_tasks ||--o| review_reassignments : is_replaced
    review_tasks ||--o| review_reassignments : is_replacement
    course_members ||--o{ review_reassignments : reassigns
    review_reassignments ||--|| review_notification_deliveries : queues_mail
    course_members ||--o{ review_identity_audits : queries
    work_versions ||--o{ review_identity_audits : is_audited
    review_tasks o|--o{ review_identity_audits : may_scope_query

    work_versions ||--o| revision_versions : extends_version
    work_versions ||--o{ revision_versions : is_base_sealed
    revision_versions ||--o{ revision_responses : contains
    review_feedback ||--o{ revision_responses : receives_response
    revision_responses ||--o| revision_response_locations : locates_revision
```

每个已发布席位有至少一项历史任务，实际是否已收到有效意见只由 `review_slot_results` 决定。原任务与历次替补始终指向同一席位，补派事件关联两项具体任务。封存稿用于定位原反馈，修订稿用于定位回应后的改动。

## 2. OD-02 到 OD-03 的共享接口

| 暂定引用 | 必须保留的语义 |
| --- | --- |
| `courses.id`、`course_members.id`、`course_members.course_id` | 评阅人、作者、讨论者、补派人与查询者引用课程成员身份。课内角色和作业授权由服务核对。 |
| `assignments.id`、`assignments.course_id` | 互评轮次归属于一项作业。由作业所在课程确定候选成员及策略。 |
| `assignment_requirement_versions.id`、`assignment_id`；`evaluation_criteria.id`、`requirement_version_id` | 发布互评时冻结一份同作业的要求版本。意见选择该版本包含的一个维度。 |
| `submission_records.id`、`assignment_id`、`author_member_id`、`current_version_id?`、`sealed_version_id?` | 每份作业每位学生至多一条提交记录。当前稿与封存稿均来自本提交记录，封存后只能创建独立修订。 |
| `work_versions.id`、`submission_record_id`、`version_no` | 每次成功写入保留一个版本；版本号在同一提交记录内唯一。草稿版本须有可辨状态，确认前不会替换任何已提交版本。评阅引用封存稿，修订扩展引用同一提交记录的后续版本。 |
| `submission_receipts.work_version_id` | 首交和换稿成功后对原交稿版本生成回执。独立修订无需生成初稿回执。 |
| `assignment_qa_spaces`、`assignment_questions`、`assignment_answers`、`answer_visibility_members` | 答疑区归属作业，回复保留历史。指定名单用关系表表达，学生读取时同时校验作业访问权与答复可见范围。详细拆表及范围字段由 OD-02 确认。 |

验收时重点对齐 ID 类型、表名、要求版本和维度的归属键、同一提交记录的当前稿和封存稿指针，以及修订稿复用的版本存储方式。若 OD-02 采用复合主键或不同版本拆表，须同步更新本图、对应外键和走查路径。

## 3. 外键走查

**原稿、任务与回应** 从 `work_versions.id` 找到 `review_slots.sealed_version_id`，再沿 `review_tasks.slot_id`、`review_feedback.task_id` 查到历次评阅。以 `revision_responses.feedback_id` 找到回应，并用 `revision_responses.revision_version_id` 打开对应的 `revision_versions`。历史回应直接引用原评语，后续有效结果发生切换时仍可追溯。

**有效结果** 按 `review_slot_results.slot_id` 读取当前选择，经 `review_slot_results.feedback_id → review_feedback.id` 取得计入的意见。由意见返回的任务须属于同一席位。

**补派历史链** `review_slots.id → review_tasks.slot_id → review_reassignments.replaced_task_id / replacement_task_id`。原任务和替补的评阅人分别由各自的 `reviewer_member_id` 获得。

**版本对照链** 从 `revision_versions.work_version_id` 取得所选修订文件，从 `base_sealed_version_id` 取得封存初稿。原文定位随意见指向初稿，修订定位随反馈回应指向当前选定的修订版。

## 4. 三范式复核

课程成员、要求版本、评价维度、作品版本、答复历史及名单各自独立。图中的当前稿、封存稿和当前有效答复属于可追溯的选择关系，事务保证选择的目标属于其父记录。反馈通过任务及席位派生封存稿，补派通过任务派生原评阅人。修订版复用作品版本属性，反馈回应独立关联修订版和意见。

为限定每项作业至多一轮，互评轮次同时保留作业和冻结要求版本，其归属在事务内核对。有效结果表同时保留席位和所选意见以保证席位只计一次。具体任务的身份查询同时记录其封存稿，支持仅查询整份作品且不指定任务的场景。上述引用及有意保留的展示快照见 [OD-03 分表](review-revision.md#3-三范式与保留的快照)。OD-02 的实际字段和约束合入后再复核全图。
