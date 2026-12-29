# SRS 版本与变更记录

| 版本 | 进度 | 记录 |
| --- | --- | --- |
| v0.1 | 初稿 | 建立功能需求、用例及非功能验收框架。 |
| v1.0 | 定稿待发布 | 汇总 23 个功能用例及独立用例图、6 项非功能验收方案。统一用例标记、修订查看权限和需求追溯，移除未定义的 NFC-07 引用，新增总用例图及独立的追溯矩阵 v0。定稿 PR 合并后，在对应提交上创建 Release。 |
| v1.1 | 已合入 | [#142](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142) 增补 US、FR、UC-24 至 28，明确跨班复用账号、受限会话、临时密码重置和邮箱验证，更新用例总图、分图与需求追溯。[审批评论](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/142#issuecomment-8092002705)。 |
| v1.2 | 待评审 | [#168](https://github.com/CasttiFlorenz/software-engineering-course-design/issues/168) 补齐已绑账号缺少自助恢复渠道的问题。调整 US、FR、UC-25 至 28，新增 29，首次改密后须验证邮箱，改密和换绑须验证原邮箱。补充教师重发权限、公开申请统一响应、NFC-02 及总图。按 AT-01、IT-13 检验激活中断、越权、双码换绑和重置后旧会话失效。 |

[SRS v1.2](SRS.md) | [需求追溯矩阵 v1.2](requirements-traceability.md) | [总用例图](use-cases/use-case-diagram.png)

基线生效后，在 Issue 记录变更理由、需求编号及对设计、测试和进度的影响。评审批准后通过关联 PR 更新规约、用例和追溯矩阵。合并后登记 Issue、评审结论、PR 和生效版本。
