<div align="center">

# 加弹智问 · 基于知识库的加弹生产工艺问答系统

**面向化纤加弹工艺场景的 RAG 知识问答与知识治理系统**  
把设备说明书、工艺规程、质量标准与异常处理记录，变成"问得出来、追得到原文"的可信答案。

![Vue 3](https://img.shields.io/badge/Vue-3-42b883?logo=vue.js&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-5-3178C6?logo=typescript&logoColor=white)
![Vite](https://img.shields.io/badge/Vite-build-646CFF?logo=vite&logoColor=white)
![TDesign](https://img.shields.io/badge/UI-TDesign-0052D9)
![Go](https://img.shields.io/badge/Backend-Go-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-pgvector-4169E1?logo=postgresql&logoColor=white)
![License](https://img.shields.io/badge/License-MIT-green)

<p><strong>项目速览</strong>：20 道实测题 · 347 处引用 · 覆盖 18 篇工艺资料 · 27 个源码快照 · 24 张实测截图 · 4 段核心代码节选</p>

</div>

![问答主界面：流式回答与引用标注](screenshots/S07问答界面与回答.png)

> 本仓库为毕业设计作品的**展示仓库**：包含现行设计文档、实测截图、核心代码节选、个人改动源码快照与 20 题实测验收材料，不是完整可运行工程。系统基于开源项目 [Tencent WeKnora](https://github.com/Tencent/WeKnora)（MIT）二次开发，个人工作范围见 [NOTICE.md](NOTICE.md)。

---

## 项目简介

化纤加弹车间的工艺知识分散在设备说明书、工艺规程、工艺单、质量标准与历史异常记录中：新员工查参数要翻多份 PDF；遇到毛丝、断头、染色不匀等问题时，难以快速定位原因；不同设备型号、产品规格的工艺要求也容易混用。

**加弹智问**围绕这一场景，采用 **RAG 检索增强 + ReAct Agent + Wiki 结构化治理** 的路线：

- 用自然语言提问，系统完成关键词 + 向量混合检索、重排与证据整理，由大模型生成**带引用出处**的回答；
- 回答中的 `<kb>` 引用绑定文档、分块与版本号，可定位回 PDF 原文；
- 后台将工艺资料持续整理为 **Wiki 词条页、事实卡与知识图谱**，对证据做逐字校验，形成"问答 → 反馈 → 补充知识"的维护闭环；
- 提供细粒度 RBAC 权限矩阵与移动端问答适配，并支持对话中调用技能生成 Word / Excel / PPT 产物。

> 系统仅提供工艺知识查询与辅助分析，不直接控制生产设备，也不能替代工艺审批和现场安全操作规程。

---

## 功能亮点

### 1. 工艺知识问答与引用溯源

- 自然语言多轮问答，SSE 流式输出，思考过程、工具调用与最终回答分阶段展示；
- ReAct Agent 按需调用 `search_knowledge`、`read_document` 等工具；
- 检索链路治理：同参检索复用（同一轮内相同只读检索直接回放）、查询向量缓存、检索提示单例、Rerank 失败降级；实测同一问题从 30 轮 / 30 次检索降至 11 轮 / 3 次检索，耗时 2m16s → 32.43s；
- 引用标签 `<kb>` 绑定分块、文档与版本号，点击可打开 PDF 并定位来源区域；旧引用失效时明确降级提示；
- 支持回答点赞 / 点踩反馈。

<p align="center">
  <img src="screenshots/S09引用来源标注.png" width="49%" alt="引用来源标注：左侧回答 + 右侧 PDF 原文定位" />
  <img src="screenshots/S10回答评价.png" width="49%" alt="回答评价：点赞、点踩与反馈入口" />
</p>

### 2. 知识库与文档处理

- 支持 PDF、Word、Excel 等工艺资料上传、解析与分段；
- 可视化查看解析进度与处理 **Trace**（解析、分块、向量化、摘要、自动打标、Wiki 等阶段的耗时与状态）；
- 支持自定义候选分类的批量自动打标：只从候选分类中选择，均不属于时不打标签；整批任务串行执行、持久化进度并防重复提交；
- 关键词检索修复 ParadeDB `score + NOT` 同层冲突的 SQL 问题，恢复混合检索的关键词通道。

<p align="center">
  <img src="screenshots/S03资料上传1.png" width="49%" alt="资料上传" />
  <img src="screenshots/S04解析.png" width="49%" alt="文档解析与状态" />
</p>
<p align="center">
  <img src="screenshots/S05查看解析trace.png" width="100%" alt="解析 Trace 时间线" />
</p>

### 3. Wiki 知识治理与知识图谱

- 对文档做结构化抽取：事实卡、词条、关系断言，经逐字证据校验与准入后发布；
- 长文档分批抽取、成功批次检查点复用、失败批自适应二分与独立 repair 超时；
- 确定性修复 LLM 返回 JSON 中的非法 LaTeX 转义（如 `\mu`），截断输出仍按失败处理；
- Wiki 页面与知识图谱可视化，支持按摘要 / 实体 / 概念筛选与聚焦。

<p align="center">
  <img src="screenshots/S15Wiki页面.png" width="49%" alt="Wiki 页面" />
  <img src="screenshots/S16Wiki词条展示.png" width="49%" alt="Wiki 词条" />
</p>
<p align="center">
  <img src="screenshots/S17知识图谱页.png" width="100%" alt="知识图谱" />
</p>

### 4. 细粒度 RBAC 权限与后台管理

- 五类空间角色：所有者 / 管理员 / 编辑 / 员工 / 访客，差异化控制知识库、智能体、空间成员与设置入口；
- 上锁的内部文件对访客不可见；资源所有权与组织共享共同参与权限判定；
- 权限设计以 [`docs/权限矩阵设计_v1.0.md`](docs/权限矩阵设计_v1.0.md) 为唯一权威口径；
- 后台提供任务队列、模型配置、自动化任务等运维能力，并支持钉钉 IM 机器人渠道。

<p align="center">
  <img src="screenshots/S18所有者视图（编辑删除空间）.png" width="49%" alt="所有者视图" />
  <img src="screenshots/S19管理员视图1（控制全空间知识库与智能体）.png" width="49%" alt="管理员视图" />
</p>
<p align="center">
  <img src="screenshots/S21员工视图（可见上锁文件）.png" width="49%" alt="员工视图" />
  <img src="screenshots/S23访客视图（不可见上锁内部文件）.png" width="49%" alt="访客视图" />
</p>

### 5. 技能产物生成与自动化任务

- 对话中可调用技能生成 **Excel / Word / PPT** 等文件产物并归档，回答中同时给出数据来源引用；
- 自动化页内置 3 个加弹工艺样例模板（每日工艺问答巡检、文档解析状态周报、毛丝绊丝缺陷要点汇总），可一键预填后保存为真实任务。

<p align="center">
  <img src="screenshots/S14借助技能生成文件.png" width="70%" alt="借助技能生成文件产物" />
</p>

### 6. 移动端适配

- ≤767px 断点下采用"一屏只做问答"布局：顶栏收敛、建议问题单列卡片、输入框胶囊化并适配底部安全区；
- 抽屉式会话历史与知识库入口；设置抽屉全屏并提供显式关闭按钮；审计列收敛为 4 列；
- Wiki / 图谱在移动端给出"该功能仅支持电脑端查看"占位与返回入口。

<p align="center">
  <img src="screenshots/S26移动端问答首页.png" width="26%" alt="移动端问答首页" />
  <img src="screenshots/S29移动端技能生成结果.png" width="26%" alt="移动端技能生成结果" />
</p>

### 7. 应用内功能导览

- 首次进入自动展示一次新手导览，帮助快速理解「知识库 → 提问与引用 → 智能体 / 自动化 → 设置」主路径；
- 桌面端 7 步并高亮当前侧栏入口；移动端为 4 步居中精简导览；智能体、自动化在无权限或未启用时作为可选步骤自动跳过；
- 看过后可在左下角头像菜单「功能导览」重新打开，设置弹窗打开时不会打断自动弹出。

更多截图见 [`screenshots/`](screenshots/)（共 24 张，涵盖登录、上传解析、问答引用、Wiki 与知识图谱、权限与后台）。

---

## 系统架构

![系统架构图](docs/architecture.png)

核心数据链路：

**工艺资料 → 解析与分块（标题感知 / 表格保留）→ 知识库与索引（关键词 + 向量）→ 检索增强（混合召回 · Rerank 精排与降级 · 同参复用与查询向量缓存）→ 问答与引用溯源（ReAct Agent · SSE · 版本号 · 证据缺失明示）→ Wiki 知识治理（事实卡 / 词条 / 关系 / 图谱）**

矢量图见 [docs/architecture.svg](docs/architecture.svg)。

---

## 设计文档

| 文档 | 内容 |
|---|---|
| [系统设计与实现说明（现行）](docs/系统设计与实现说明（现行）.md) | 现行架构、资料接入、检索增强、答案可靠性、引用与版本溯源、Wiki 治理、权限模型、功能导览与移动端适配、验证状态与已知局限 |
| [权限矩阵设计 v1.0](docs/权限矩阵设计_v1.0.md) | 所有者 / 管理员 / 编辑 / 员工 / 访客五角色权限矩阵，资源所有权、组织共享与上锁文件隔离口径 |

---

## 代码导览

### 核心代码节选（带中文注释）

| 文件 | 对应模块 | 关键设计 |
|---|---|---|
| [code/01_retrieval_replay_cache_excerpt.go](code/01_retrieval_replay_cache_excerpt.go) | ReAct 工具循环（`internal/agent/act.go`） | 同轮同参只读检索复用（per-turn replay cache）：仅缓存成功的只读检索结果，按工具名 + 规范化 JSON 参数签名回放，写操作与实时抓取不缓存 |
| [code/02_finalize_excerpt.go](code/02_finalize_excerpt.go) | 答案生成与可靠性（`internal/agent/finalize.go`） | 最终整理阶段只返回工具调用或泄漏 `<tool_call>` 标记时，移除工具协议后做一次有界纯文本恢复 |
| [code/03_wiki_ingest_structured_excerpt.go](code/03_wiki_ingest_structured_excerpt.go) | Wiki 结构化抽取（`internal/application/service/wiki_ingest_structured.go`） | LLM 返回 JSON 的非法 LaTeX 转义确定性修复（截断不修）；每批抽取与 repair 使用独立超时预算，失败批供上层二分拆分 |
| [code/04_RelatedChunks_excerpt.vue](code/04_RelatedChunks_excerpt.vue) | 前端引用溯源组件（`frontend/src/views/chat/components/RelatedChunks.vue`） | 检索命中分块 → 点击气泡查看原文片段 → 核对出处的引用交互结构 |

### 个人改动源码快照

[`source/`](source/CHANGES.md) 收录 27 个在 WeKnora 底座上实际修改 / 新增的核心文件（约 441 KB），按 `knowledge/` 原相对路径存放：检索空转治理、答案可靠性、引用版本号与自动提取、关键词检索 SQL 修复、Wiki 结构化抽取、批量自动打标、RBAC、应用内功能导览与移动端界面改造。清单、改动摘要与验证状态见 [source/CHANGES.md](source/CHANGES.md)。

> 注：`knowledge/internal/agent/tools/search_knowledge.go` 中 2026-12-11 的多样性重排与软配额实验版在真实问答中质量复评未通过，因此没有作为亮点展示或纳入节选。

---

## 测试与验收

使用 4 类 20 题自然问法测试集，数据来源为测试账号 **001** 在本地部署系统 2026-12-11～12-15 的 4 个会话记录（只读导出，未重新调用模型）。

| 材料 | 说明 |
|---|---|
| [tests/测试集.md](tests/测试集.md) | 4 类 20 题：原理 4、工艺参数 7、质量异常 5、工艺方案与标准 4 |
| [tests/001本地会话实测记录.md](tests/001本地会话实测记录.md) | 测试环境、总体统计、逐题结果与观察 |
| [tests/001本地会话回答原文.md](tests/001本地会话回答原文.md) | 20 题回答原文（仅去除 `<kb …/>` 与残留 `</ref>` 标签） |
| [tests/加弹工艺问答测试集_001实测.xlsx](tests/加弹工艺问答测试集_001实测.xlsx) | 4 个工作表：概览、逐题结果、问答原文、引用明细 |

**总体结果**（知识库约 86 篇 / 1014 chunks，智能体「问答测试（F）」）：

- 20 / 20 题完成并带引用，无失败、无兜底回复；共 **347 处 `<kb>` 引用**（平均 17.4 处/题），覆盖 18 篇资料；
- 工具调用 90 次（平均 4.5 次/题）；单题耗时平均 38.4s、中位 30.1s、最快 14.5s、最慢 132.5s；
- 模型：Xing4.1-Preview 18 题、kimi-k2.6 2 题；回答字数平均 1904 字。

通读发现的问题如实保留：

| 题号 | 问题 | 结论 |
|---|---|---|
| #12 | DTY 毛丝产生的常见原因与排查 | **部分通过（概念混淆）**：回答主体按绊丝展开，16 次引用绊丝文献，毛丝 / 绊丝边界未区分 |
| #18 | 涤纶低弹丝质量考核指标与国标一等品要求 | **有限兜底**：指标罗列合理，但未给出国标一等品限值，文末主动说明知识库未提供 |
| #17 | DTY 与高弹丝工艺路线区别 | 开头声明直接对比描述有限，随后从 D/Y、拉伸比、热箱温度等参数维度归纳 |

验收口径：SSE 完成、HTTP 200 或历史可读不等于答案正确；本轮只做数据库只读取证与文本通读，引用点击定位与逐句对应关系未在本轮验证。

---

## 快速开始（完整源码环境）

本展示仓库不含可运行工程；完整系统的部署形态如下（概要）：

```bash
# 1. 配置 LLM / Embedding / Rerank 模型与数据库连接
cp .env.example .env

# 2. 使用 Docker Compose 启动前端、Go 后端、docreader、PostgreSQL、Redis、Neo4j 等服务
docker compose up -d

# 3. 浏览器访问前端（Nginx :8083），后端健康检查 :8084/health
```

技术栈：Vue 3 + TypeScript + Vite + TDesign · Go 后端 · PostgreSQL（pgvector / ParadeDB）· Redis（asynq 异步队列）· Neo4j · docreader 文档解析 · 可插拔向量库（Qdrant / Milvus / OpenSearch）· LLM 大模型服务。

---

## 目录导览

```
github-showcase/
├── README.md
├── LICENSE                    # 上游 Tencent WeKnora MIT 许可证（保留原文）
├── NOTICE.md                  # 来源声明、个人工作范围与第三方组件
├── docs/
│   ├── architecture.png/.svg  # 自绘系统架构图
│   ├── 系统设计与实现说明（现行）.md
│   └── 权限矩阵设计_v1.0.md
├── screenshots/               # 24 张实测截图（S00–S34 精选）
├── code/                      # 4 段核心代码节选（带中文注释）
├── source/                    # 27 个个人改动源码文件快照 + CHANGES.md
└── tests/                     # 20 题测试集、001 实测记录、回答原文与实测工作簿
```

截图编号说明：`S00–S02` 登录与知识库列表、`S03–S06` 资料上传与解析、`S07–S13` 问答与引用、`S15–S17` Wiki 与知识图谱、`S18–S25` 权限与设置面板、`S26–S31` 移动端适配、`S32–S34` 后台任务 / 模型配置 / 自动化任务（部分同批次截图未纳入本仓库）。

---

## 已知局限与 Roadmap

- [ ] 治理近义缺陷概念（毛丝 / 绊丝）的检索消歧与证据覆盖，补齐被遗漏的核心工艺要点；
- [ ] 扩充多设备型号、多产品规格的工艺资料与评测集，增加跨文档对比、参数表推理类问题；
- [ ] 补充在线演示环境或 30–60 秒演示视频（提问 → 流式回答 → 点击引用定位原文）；
- [ ] 完善自动化评测报表，使每一轮回归结果可一键对比；
- [ ] 继续跟进文档版本自动提取稳定性与长文档 Wiki 重跑验证。

已知局限详见 [系统设计与实现说明（现行）· 第 10 节](docs/系统设计与实现说明（现行）.md#10-已知局限)。

---

## 致谢与许可

- 感谢 [Tencent WeKnora](https://github.com/Tencent/WeKnora) 提供的企业级知识管理框架底座（MIT License）；
- 本仓库文档、架构图、实测截图、源码快照与测试验收材料为本人毕业设计成果；`code/` 与 `source/` 中同时包含上游框架代码与本人修改，具体范围见 [NOTICE.md](NOTICE.md) 与 [source/CHANGES.md](source/CHANGES.md)；
- 许可证：[LICENSE](LICENSE)（MIT，保留 Tencent 版权声明与许可条款）。