# 个人核心改动源码快照 · 说明

本目录是毕业设计中**本人在 WeKnora 底座上实际修改的核心源码文件快照**，不是完整工程，不能单独编译或运行。所有文件按原仓库 `knowledge/` 内的相对路径存放，便于对照上游版本查看改动位置。

- 框架底座：[Tencent WeKnora](https://github.com/Tencent/WeKnora)（MIT License），版权归 Tencent 及贡献者所有；
- 本目录仅收录与加弹工艺问答落地直接相关、经本人修改或新增的文件（共 27 个，约 441 KB），不包含完整 `knowledge/` 工程、模型权重、数据卷与 `.env`；
- 片段化、带中文导读注释的精简版见仓库根目录 [`code/`](../code/)。

## 改动清单与验证状态

| 模块 | 文件（相对 `knowledge/`） | 主要改动 | 验证状态（截至 2026-12-22） |
|---|---|---|---|
| 检索空转治理 | `internal/agent/act.go`、`internal/agent/engine.go`、`internal/agent/search_guidance_test.go` | ① 同轮同参只读检索复用（per-turn replay cache）；② 检索指导提示原位更新（提示单例）；③ 与查询向量缓存配合降低重复检索 | 2026-12-12 定向测试通过；同一 DTY 毛丝问题真实复测：30 轮→11 轮、实际检索 30→3 次、耗时 2m16s→32.43s |
| 答案生成可靠性 | `internal/agent/finalize.go` | 最终整理只返回工具调用或泄漏 `<tool_call>` 时的有界纯文本恢复；答案泄漏兜底与证据缺失明示约束 | 对应回答链路随 2026-12-12 复测验证；精简约 60 行见 `code/02_finalize_excerpt.go` |
| 引用与版本溯源 | `internal/agent/tools/read_document.go`、`internal/application/service/knowledge_version_extract.go`、`internal/application/service/knowledge_version_extract_test.go` | ① `version` 属性贯通检索/阅读→模型输出→`<kb>` 引用→前端徽标（含 `read_document` 路径补齐）；② 摘要任务后 LLM 自动提取正文版本号，带四道防编造校验且不覆盖已有值 | 2026-12-14 单测与真实问答验证：`search_knowledge` 路径 17/17、`read_document` 路径 29/29 引用带版本；自动提取 8 篇样本成功 5 篇，偶发失败根因待查 |
| 关键词检索修复 | `internal/application/repository/retriever/postgres/repository.go` | ParadeDB `paradedb.score(id) + NOT (...)` 同层导致 `Unsupported query shape` 的 SQL 冲突，用「内层评分排序 + 外层过滤」子查询修复，无排除条件时保持原 SQL 不变 | 2026-12-12 新增单测 + 检索包回归 + 本机编译通过；恢复关键词通道的端到端问答效果尚未单独复测 |
| Wiki 结构化抽取 | `internal/application/service/wiki_ingest_structured.go`、`internal/application/service/wiki_write_row_guard.go` | ① LLM 返回 JSON 中非法 LaTeX 转义（如 `\mu`）的确定性修复；② 长文档分批抽取、成功批次断点、失败批二分与独立 repair 超时；③ 单来源 summary 页行数保护拒写时保留旧版、op 记为已落地；共享页缺行身份反馈有界重试 | 单测与 `go build ./internal/...` 通过；2026-12-17 修复后真实重跑仍待验证 |
| 批量自动打标 | `internal/application/service/knowledge_auto_tag.go` | 候选分类约束（无匹配不打标）、单任务串行批处理、Redis 进度与并发锁、跳过已有手动标签文档 | 2026-12-16 定向单测与真实测试库 5 篇样例验证通过（4 篇正确归类、无关文档 0 标签） |
| 细粒度 RBAC | `internal/router/rbac.go`、`internal/types/tenant_member.go`、`internal/application/access/context.go`、`ownership.go`、`kb_search.go`、`files.go` | 所有者/管理员/编辑/员工/访客五角色权限矩阵、资源所有权、组织共享与上锁资料对访客不可见；权限设计以 `docs/权限矩阵设计_v1.0.md` 为唯一权威口径 | 对应权限阶段定向测试已随开发记录执行；本展示仓库不复跑服务端测试 |
| 前端移动端适配与界面调整 | `frontend/src/views/platform/index.vue`、`frontend/src/views/creatChat/creatChat.vue`、`frontend/src/components/UserMenu.vue`、`frontend/src/components/settings/SettingDrawer.vue`、`frontend/src/components/css/suggested-questions.less`、`frontend/src/views/automation/automationSamples.ts`、`frontend/src/views/chat/components/MessageFeedbackButton.vue` | ≤767px 一屏问答布局（`100dvh`、欢迎语、建议问题单列卡片、输入框移动端收敛）、移动端抽屉菜单与设置抽屉全屏、自动化样例模板、点赞/点踩选中态配色、工具栏精简等 | 2026-12-21 `type-check`、`check-i18n`、定向单测与 `npm run build` 通过；手机真机 / 浏览器视觉复核待人工完成 |
| 应用内功能导览 | `frontend/src/components/NewUserGuide.vue`、`NewUserGuide.test.ts`、`frontend/src/config/contextualGuides.ts`（配合 `views/platform/index.vue` 挂载与 `components/UserMenu.vue` 重开入口） | 桌面端 7 步高亮导览（知识库 / 新对话 / 智能体[可选] / 自动化[可选] / 系统设置）、移动端 4 步居中精简导览；移除旧「智能助手」步骤与双键等待；语义锚点 `data-guide="nav-*"`、可选步骤自动跳过；设置弹窗打开时延迟自动展示；v2 存储键与左下角头像菜单「功能导览」重开入口；六种语言文案同步 | 2026-12-22 `type-check`、`check-i18n` 17 项、`NewUserGuide.test.ts` 7 项通过；生产构建成功并部署到 8083，手机 / 页面视觉复核待人工完成 |

## 未纳入本展示仓库的内容

- 完整 `knowledge/` 工程、`weknora/` 参考副本、旧 FastAPI `backend/`、`frontend/`、数据卷、PDF 原件、模型配置与 `.env`；
- `internal/agent/tools/search_knowledge.go` 中 2026-12-11 的「MMR + 单文档软配额 `max(2, limit/3)` + 检索新增证据进度提示」实验版：该版本在 DTY 毛丝问题上的质量复评未通过（仍出现毛丝/绊丝概念混淆、核心要点遗漏），因此**不作为已验证亮点展示**，也不在本仓库中节选。

> 以上验证状态抄自项目内 `开发记录/阶段状态.md` 与验收归档；源码快照不含未提交的临时调试改动，详细证据以项目原始记录为准。