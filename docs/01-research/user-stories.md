# 研改 - 用户故事清单

**版本** v1.2 | **状态** 待文档评审 | [变更记录](../CHANGELOG.md)

共 29 条用户故事。前 23 条沿用调研编号，US-24 至 US-28 源于 [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142)。[#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) 修订 US-25 至 US-28，并新增 US-29。

| 故事 | 使用者 | 来源 |
| --- | --- | --- |
| [US-01 发布作业](#us-01) | 教师 | [R01](stories/sources/R01.md) |
| [US-02 修订已发布作业要求](#us-02) | 教师 | [R01](stories/sources/R01.md) |
| [US-03 查看作业要求](#us-03) | 学生 | [R01](stories/sources/R01.md) |
| [US-04 首次提交作品](#us-04) | 学生 | [R02](stories/sources/R02.md) |
| [US-05 替换已提交作品](#us-05) | 学生 | [R02](stories/sources/R02.md) |
| [US-06 核对提交回执](#us-06) | 学生 | [R02](stories/sources/R02.md) |
| [US-07 提交作业疑问](#us-07) | 学生 | [R03-1](stories/sources/R03-1.md) |
| [US-08 发布统一答复](#us-08) | 获授权助教 | [R03-1](stories/sources/R03-1.md)、[R03-2](stories/sources/R03-2.md) |
| [US-09 查看统一答复](#us-09) | 学生 | [R03-2](stories/sources/R03-2.md) |
| [US-10 检查评阅人数](#us-10) | 获授权助教 | [R04-2](stories/sources/R04-2.md) |
| [US-11 分配并发布互评任务](#us-11) | 教师 | [R04-1](stories/sources/R04-1.md) |
| [US-12 查看本人评阅任务](#us-12) | 评阅人 | [R04-1](stories/sources/R04-1.md)、[R05](stories/sources/R05.md) |
| [US-13 核对作品及评阅人身份](#us-13) | 教师 | [R05](stories/sources/R05.md) |
| [US-14 提交评阅意见](#us-14) | 评阅人 | [R05](stories/sources/R05.md)、[R06](stories/sources/R06.md) |
| [US-15 按维度和位置查看反馈](#us-15) | 作者 | [R06](stories/sources/R06.md) |
| [US-16 针对评语发起追问](#us-16) | 作者 | [R07](stories/sources/R07.md) |
| [US-17 匿名回复评语追问](#us-17) | 评阅人 | [R07](stories/sources/R07.md) |
| [US-18 查看漏评清单](#us-18) | 助教 | [R08](stories/sources/R08.md) |
| [US-19 补派漏评任务](#us-19) | 获授权助教 | [R08](stories/sources/R08.md) |
| [US-20 记录反馈处理及修改位置](#us-20) | 作者 | [R09](stories/sources/R09.md) |
| [US-21 提交修订稿](#us-21) | 作者 | [R09](stories/sources/R09.md)、[R10](stories/sources/R10.md) |
| [US-22 按评语验收修订](#us-22) | 教师 | [R10](stories/sources/R10.md) |
| [US-23 查看作品版本差异](#us-23) | 获授权助教 | [R10](stories/sources/R10.md) |
| [US-24 维护课程成员](#us-24) | 教师 | [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142) |
| [US-25 登录与退出](#us-25) | 课程成员 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |
| [US-26 人工恢复账号](#us-26) | 课程成员 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |
| [US-27 修改本人密码](#us-27) | 课程成员 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |
| [US-28 绑定或更换邮箱](#us-28) | 课程成员 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |
| [US-29 忘记密码](#us-29) | 课程成员 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) |


<a id="us-01"></a>

## US-01 发布作业

作为教师，我希望一次发布完整的作业要求，以便全班按同一标准准备作品。

- **Given** 草稿已填说明、格式、期限及评价维度。
- **When** 发布作业。
- **Then** 本班学生看到 V1 和发布时间，其他班级不可见。

来源：[R01](stories/sources/R01.md)

<a id="us-02"></a>

## US-02 修订已发布作业要求

作为教师，我希望更正已发布的要求，以便学生能区分新旧通知。

- **Given** 已发布 V1 且尚未进入互评。
- **When** 更正截止时间。
- **Then** 生成 V2，旧版与修改时间可查。

来源：[R01](stories/sources/R01.md)

<a id="us-03"></a>

## US-03 查看作业要求

作为学生，我希望确认当前生效的作业要求，以便避免按过期通知交稿。

- **Given** 教师已更正要求。
- **When** 从作业列表打开详情。
- **Then** 页面展示最新版本的说明、格式、期限和评价维度。

来源：[R01](stories/sources/R01.md)

<a id="us-04"></a>

## US-04 首次提交作品

作为学生，我希望首次提交作品，以便确认文件已被接收。

- **Given** 作业开放且本人未交稿。
- **When** 上传合规文件并提交。
- **Then** 保存 V1，回执列出提交编号、时间、文件名及状态。

来源：[R02](stories/sources/R02.md)

<a id="us-05"></a>

## US-05 替换已提交作品

作为学生，我希望在截止前替换错交的文件，以便以正确版本参加互评。

- **Given** 允许替换且已有 V1。
- **When** 在截止前成功上传新文件。
- **Then** V2 成为待封存稿并生成新回执，V1 仍可查。

来源：[R02](stories/sources/R02.md)

<a id="us-06"></a>

## US-06 核对提交回执

作为学生，我希望核对交稿回执，以便确认同学实际评阅哪一版。

- **Given** 本人换稿成功且已截止封存。
- **When** 打开本人回执。
- **Then** 文件名和时间与最后一次成功提交一致，评阅版本为封存稿。

来源：[R02](stories/sources/R02.md)

<a id="us-07"></a>

## US-07 提交作业疑问

作为学生，我希望针对某份作业匿名提问，以便在不公开身份的情况下澄清疑问。

- **Given** 答疑开放且本人有作业访问权。
- **When** 选择匿名并提交非空问题。
- **Then** 问题归入该作业，本人看到待答复状态，同学看不到我的身份。

来源：[R03-1](stories/sources/R03-1.md)

<a id="us-08"></a>

## US-08 发布统一答复

作为获授权助教，我希望把共性问题的答复发布给指定范围，以便减少重复解答并保护提问者。

- **Given** 已有学生提问。
- **When** 选择可见范围并发布统一答复。
- **Then** 范围内学生看到答复与更新时间，答复不显示提问者标识。

来源：[R03-1](stories/sources/R03-1.md)、[R03-2](stories/sources/R03-2.md)

<a id="us-09"></a>

## US-09 查看统一答复

作为学生，我希望查看当前有效的统一答复，以便按最新解释完成作业。

- **Given** 我在可见范围且答复已更新。
- **When** 打开答疑页。
- **Then** 显示问题、最新答复、更新时间和统一答复标记。

来源：[R03-2](stories/sources/R03-2.md)

<a id="us-10"></a>

## US-10 检查评阅人数

作为获授权助教，我希望在分配前检查每稿评阅人数，以便避免发布无法完成的任务。

- **Given** 候选名单已封存且每稿最多可分配两人。
- **When** 设置每稿三人并检查。
- **Then** 显示上限与人数不足原因，阻止发布。

来源：[R04-2](stories/sources/R04-2.md)

<a id="us-11"></a>

## US-11 分配并发布互评任务

作为教师，我希望批量发布互评任务，以便让每份稿件得到相同数量的独立反馈。

- **Given** 四人均有效交稿且每稿需两人。
- **When** 确认发布。
- **Then** 共八个任务，每稿两位不同评阅人，每人两份且无自评。

来源：[R04-1](stories/sources/R04-1.md)

<a id="us-12"></a>

## US-12 查看本人评阅任务

作为评阅人，我希望查看本人待评作品，以便按期限完成评阅。

- **Given** 已收到互评任务。
- **When** 进入个人任务列表并打开一份作品。
- **Then** 显示状态、期限和匿名封存稿，不能打开他人任务。

来源：[R04-1](stories/sources/R04-1.md)、[R05](stories/sources/R05.md)

<a id="us-13"></a>

## US-13 核对作品及评阅人身份

作为教师，我希望核查一份作品的评阅关系，以便处理互评争议。

- **Given** 已有评阅任务且具备身份查询权限。
- **When** 查询该作品。
- **Then** 显示作者和评阅人，记录查询者与时间。

来源：[R05](stories/sources/R05.md)

<a id="us-14"></a>

## US-14 提交评阅意见

作为评阅人，我希望对具体段落提出建议，以便让作者知道哪里需要改进。

- **Given** 已打开本人任务且评阅期未结束。
- **When** 选择维度、标出位置并提交意见。
- **Then** 意见关联该维度、封存版本和位置。

来源：[R05](stories/sources/R05.md)、[R06](stories/sources/R06.md)

<a id="us-15"></a>

## US-15 按维度和位置查看反馈

作为作者，我希望从反馈返回原文位置，以便理解意见针对的内容。

- **Given** 已发布定位意见且后来提交了修订稿。
- **When** 点击该意见的定位。
- **Then** 打开封存初稿的对应段落，整篇意见显示整篇标记。

来源：[R06](stories/sources/R06.md)

<a id="us-16"></a>

## US-16 针对评语发起追问

作为作者，我希望针对一条含糊评语追问，以便弄清评阅人的建议。

- **Given** 意见已发布且讨论开放。
- **When** 提交追问。
- **Then** 追问出现在原意见讨论串，对应评阅人可见，双方保持匿名。

来源：[R07](stories/sources/R07.md)

<a id="us-17"></a>

## US-17 匿名回复评语追问

作为评阅人，我希望回复作者的追问，以便补充具体修改建议。

- **Given** 本人评语下有追问且允许回复。
- **When** 发送回复。
- **Then** 作者在原讨论串看到匿名回复，其他评阅人无法代为回复。

来源：[R07](stories/sources/R07.md)

<a id="us-18"></a>

## US-18 查看漏评清单

作为助教，我希望筛出未收齐反馈的作品，以便确定需要补派的数量。

- **Given** 有进度权限且评阅期已结束。
- **When** 查询目标为两份而只收到一份有效评阅的作品。
- **Then** 列表显示目标二、有效一、缺一。

来源：[R08](stories/sources/R08.md)

<a id="us-19"></a>

## US-19 补派漏评任务

作为获授权助教，我希望为缺评席位补派评阅人，以便让作者补齐反馈。

- **Given** 有一个缺评席位和合格替补。
- **When** 确认补派。
- **Then** 替补看到补派任务，生成邮件待办，原任务迟交不自动计数。

来源：[R08](stories/sources/R08.md)

<a id="us-20"></a>

## US-20 记录反馈处理及修改位置

作为作者，我希望逐条记录意见的处理方式，以便向教师解释修改依据。

- **Given** 已有评语和修订草稿。
- **When** 标记采纳并填写理由和修改位置。
- **Then** 回应同时关联原意见和当前修订版本。

来源：[R09](stories/sources/R09.md)

<a id="us-21"></a>

## US-21 提交修订稿

作为作者，我希望提交独立的修订稿，以便保留原稿与修改过程。

- **Given** 当前修订草稿符合提交条件。
- **When** 在修订期内确认提交。
- **Then** 形成独立修订版本，封存稿和原有反馈不变。

来源：[R09](stories/sources/R09.md)、[R10](stories/sources/R10.md)

<a id="us-22"></a>

## US-22 按评语验收修订

作为教师，我希望按评语核对修订结果，以便判断作者如何使用反馈。

- **Given** 作者已提交回应与修订稿。
- **When** 选中一条未采纳的意见。
- **Then** 可对照原文、意见和保留原方案的理由。

来源：[R10](stories/sources/R10.md)

<a id="us-23"></a>

## US-23 查看作品版本差异

作为获授权助教，我希望并排查看初稿和指定修订稿，以便快速定位实质改动。

- **Given** 拥有修订查看权限且两版均为受支持文本。
- **When** 选择一个修订版本进行比较。
- **Then** 并排展示两版并标出修改和删除，切换版本时同步更新。

来源：[R10](stories/sources/R10.md)

<a id="us-24"></a>

## US-24 维护课程成员

作为教师，我希望把新生加入课程并能单独移除退课学生，以便用同一份名单管理访问资格。

- **Given** 我负责本课程，名单中有新生、已在其他班上课的学生和重复行。
- **When** 我逐个录入学生或上传 CSV，再移除一名退课学生。
- **Then** 每个学号在本班只有一条关系。错误行有行号和原因。已有账号沿用原凭据，退课只停用本班关系。

来源为 [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142)，实施任务见 [#135](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/135)。

<a id="us-25"></a>

## US-25 登录与退出

作为课程成员，我希望登录后直接回到当前激活步骤，完成激活后再访问课程，退出时清除自己的资料。

- **Given** 我使用学号或工号登录，可能尚未完成激活。
- **When** 我首次登录、在激活中途退出后重登，或在同一浏览器切换账号。
- **Then** 系统分别引导我设置密码、继续验证邮箱或进入课程。退出后旧会话及迟到的资料响应不能显示上一人的信息。

来源为 [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)。

<a id="us-26"></a>

## US-26 人工恢复账号

作为课程成员，我希望在激活前丢失密码或无法使用原邮箱时，经身份核验恢复账号。

- **Given** 我在激活前忘记密码，或已无法接收原邮箱邮件。
- **When** 我按身份和账号状态向本课教师或维护员申请帮助。
- **Then** 本课教师只能为尚未激活且无已验证邮箱的有效学生重发临时密码。其他人工恢复由维护员核验并留痕。办结后我必须重新设密、验证邮箱。

来源为 [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)。

<a id="us-27"></a>

## US-27 修改本人密码

作为课程成员，我希望首次登录时替换临时密码，日后凭当前密码和已验证邮箱确认改密。

- **Given** 我正使用临时密码，或已经激活账号。
- **When** 我提交当前密码和新密码，已激活时另提交原邮箱收到的改密验证码。
- **Then** 首次改密后仅能继续验证邮箱。日常改密成功后原密码、旧会话与未完成的验证请求均失效，后续使用新密码登录。

来源为 [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)。

<a id="us-28"></a>

## US-28 绑定或更换邮箱

作为课程成员，我希望确保新邮箱属于本人，并防止他人只凭密码转移账号。

- **Given** 我已设置个人密码，准备验证邮箱或更换现有邮箱。
- **When** 我核验当前密码，首次绑定时输入目标邮箱验证码，正常换绑时分别输入原邮箱和新邮箱验证码。
- **Then** 全部校验通过后系统才更新邮箱。首次绑定完成激活，换绑失败时原邮箱仍可使用。

来源为 [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)。

<a id="us-29"></a>

## US-29 忘记密码

作为课程成员，我希望忘记密码时通过已验证邮箱自行恢复登录。

- **Given** 我的账号已激活，我仍可使用绑定邮箱。
- **When** 我在登录页提交学号或工号，再输入收到的重置码和新密码。
- **Then** 重置成功后必须重新登录，原密码、旧会话及原验证码均失效，已绑定邮箱与课程资格不变。

来源为 [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168)。
