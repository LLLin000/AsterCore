# AsterViz v3 — Native Scientific Component & Chat Multi-Format Renderer RFC

> **Status**: v3 Direction Confirmed (Supersedes old Phase 01–05 Generative Scene DSL)  
> **Scope**: `AsterCore/asterviz`, `AsterCore/vizui`, `AsterUI/agent`, `AsterNous/ui`, `AsterLab`  
> **Related Specs**: `AsterNous/docs/design/01-harness-kernel-architecture.md` (§7.4), `AsterNous/docs/design/03-frontend-ui-architecture.md`

---

## 1. 为什么必须转向（实证与架构复盘）

旧版 `AsterViz Next`（Phase 01–05）试图构建一套让 LLM 通过 `viz` 工具与 `asterviz-inline` 编写 JSON 声明式 UI 树（`SceneDocument` + 69 个混杂原语 + `$state`/`$derived` 补丁）的通用生成式 UI 运行时。经过实机与基准验证，该方向存在不可调和的结构性缺陷：

1. **Prompt 税与高错误率（B5 基准实证）**：`AsterCore/asterviz/catalog.go` 的 `InteractiveSceneJSONSchema()` 达 248 行 / 10.8 KB，混合了 `column`/`row`/`flow_inline` 布局原语、`plate_grid`/`gel_lanes` 领域原语与 `vessel`/`slider` 控件原语，每轮冷前缀消耗 ~2,500–3,000 tokens。B5 基准中 B/C/D 三组 120 次运行调用 `viz` **0 次**；A 组调用 24 次失败 13 次（错误率 **>54%**，含单题连续 6 次 `VIZ_BINDING_ERROR`）。
2. **「通用拼积木」悖论**：给模型 69 个未训练过的私有组件原语，模型既没有足够先验把拼装写对，也难以拼出符合 AsterLab `90/10` 纸面美学与精密科研密度的界面；越想支持"未设计过的组件"，越容易滑向维护一套脆弱的迷你浏览器引擎。
3. **竞品路线对照结论**：
   - **Google A2UI (`a2ui-project/a2ui`)**：即便是带 18 组件目录的 A2UI 1.0 + Express DSL，仍需为每个组件写 Catalog/Validator/State-Binding，本质上与旧 `asterviz` 同构；在科研笔记本中同时维护「A2UI DSL + 原生 `.asterml`」会造成双真源与格式分裂，**明确放弃（含混合方案）**。
   - **OpenAI ChatGPT Intelligent UI (`DIL` / `<AppBlock>`)**：依靠对基座模型做 `DIL`（Markdown+JSX+JS）专有后训练 + 服务端高频重编译 + Web Worker React Reconciler，属于闭源巨头专属路线，不适合通用多模型桌面端原生 Go 应用，**明确放弃**。
   - **Tern (`stencil-hq/tern`) 的聊天内多格式渲染**：**不要求 LLM 调用庞大的 JSON UI 工具**，而是把「标准 Markdown 围栏升级为原生 GPU 图形（带统一顶栏：源码切换 / 复制 / 点击放大 / 流式保护 / 解析失败自动退回代码块）+ 工具侧通道媒体路径卡片」作为统一渲染管线。这与 AsterLab 的「纯白纸 Markdown + 后端语义连缀」哲学高度一致，且 **`mygo@v1.0.0-beta.14` 的 `ui/markdown.Options` 已原生内置对应扩展钩子**。

---

## 2. AsterViz v3 新定位与职责边界

**AsterViz 不再是"面向 LLM 的生成式 JSON UI 语言"，而是 AsterLab 与 AsterNous 共享的「原生 `.asterml` 科学组件渲染引擎 + 聊天内多格式 Markdown 围栏渲染层」：**

1. **人机同源单一真源**：笔记正文与聊天预览共享同一套 `.asterml` 语法（```` ```asterlab ```` 块）与 `AsterCore/vizui` 确定性渲染器；所有配液、孔板、稀释、凝胶、拟合计算统一走确定性 `SciGraph` / `scimath`，零私有 UI 表达式语言。
2. **零新增 LLM 工具税**：彻底移除 LLM 侧 `viz` 工具与 `asterviz-inline` 私有协议，不增加任何 Schema token 负担；LLM 只需在标准 Markdown 中自然输出 ```` ```asterlab ````、```` ```svg ````、LaTeX、表格、```` ```diff ````，或通过 `eval` 生成 SVG/PNG/独立 HTML 文件。
3. **样式与布局主权归宿主**：严格遵守 Tern 与 AsterLab 设计原则——字体、留白、90/10 主题 Token、暗室纯黑适配与响应式密度由 `AsterUI` / `AsterCore/vizui` 掌控，LLM 永不传递原始布局 spacer 或硬编码色值。

### 2.1 现有模块清理矩阵（保留黄金资产 vs 退场旧 DSL）

| 模块 / 文件群 | 处置决策 | 说明 |
|---|---|---|
| `AsterCore/vizui/*_block.go`（`plate_designer`、`plate_heatmap`、`compact_plate`、`mastermix_block`、`ratio_prep_block`、`serial_dilution_block`、`standard_curve_block`、`dose_response_block`、`gel_lanes_block`、`wb_membrane_block`、`thermocycler_block`、`cell_seeding_block`、`slide_rack_block`、`aliquot_transfer_block`、`allocation_matrix_block`、`group_compare_block`、`factorial_block`、`image_compare_block`、`qc_gate_block`、`schedule_calendar_block`、`workflow_dag_block`、`wave6_blocks`） | **保留并强化** | AsterLab 核心科研积木，同时服务笔记 Design/Run 与聊天内 ```` ```asterlab ```` 原位预览 |
| `AsterCore/vizui/projection_*.go`、`AsterCore/asterviz/{projection,projections,projections_extended,resolver,container_advisor,calculator,bioart}.go`、`ir/`、`registry/` | **保留并强化** | 确定性语义投影、容器推荐与 `DocumentIR` 投影内核 |
| `AsterCore/vizui/labsticker/` | **保留** | SVG 实验器皿贴纸、锚点与 SDF 矢量资产 |
| `AsterCore/asterviz/widget_size.go` | **保留** | 4 档确定性响应式投影尺寸（`inline`/`small`/`medium`/`large` ↔ `micro`/`compact`/`body`/`operate`） |
| **新增 `AsterCore/vizui/chatfence/`（或 `markdown_ext.go`）** | **新增** | 对接 `mygo/ui/markdown.Options` 的统一聊天多格式围栏渲染器（含 Tern 风格图框、流式保护与一键插入笔记） |
| `AsterCore/asterviz/{catalog,scene,compose_edit,compose_react,declarative,runtime}.go`（69 组件 `InteractiveSceneJSONSchema`、LLM `PatchBatch`、`$state`/`$derived` 表达式） | **标记废弃并逐步退场** | 从 LLM 工具链与热路径摘除，不再演进，待迁移完成清理 |
| `AsterCore/vizui/{scene_card,coauthor_editor,component_browser,component_tree}.go`、`AsterNous/ui/scene_card.go` | **标记废弃并退场** | 旧 `PartScene` / `PartInlineViz` 场景卡片与节点点选回传编辑 UI |

---

## 3. 响应式尺寸契约（保留 `WidgetSize` ↔ `DensityLevel`）

原生 `.asterml` 科学块在不同宿主表面继续沿用 4 档确定性密度映射，用户本地零 LLM 调用即可切换：

| `WidgetSize` | `DensityLevel` | 适用表面 | 呈现内容 |
|---|---|---|---|
| `inline` | `micro` | 行内双链 / 折叠摘要条（24–28px） | 块标题 + 核心指标 + 约束状态点 + 展开按钮 |
| `small` | `compact` | 聊天流默认卡片 / 侧栏窄列 / 手机 `402×874` | 紧凑空间预览（小孔板热图 / 比例色条 / 核心母液）+ `展开` / `插入笔记` |
| `medium` | `body` | 笔记正文标准块 / 聊天展开态 | 完整参数、派生计算表、`labsticker` 器皿与约束校验 |
| `large` | `operate` | 笔记专注编辑 / Run 台面执行 / 大图灯箱 | 全量孔板笔刷、转移矩阵、时间线与读数交互 |

---

## 4. 借鉴 Tern 的聊天内多格式渲染管线（基于 `mygo/ui/markdown.Options`）

### 4.1 统一图框契约（Tern `figure.rs` / `markdown-view` 范式）

所有升级为图形或科学预览的围栏代码块共享同一套极简纸面外壳（遵循 AsterLab `90/10` 无彩色规范与 4px 栅格）：
- **克制顶栏**：左侧单色类型图标 + 简洁中文/格式标签（零 `SC-xx`/`blk-` 内部编号）；右侧紧凑操作按钮——`源码` 切换、`复制`、以及按类型启用的 `放大`（SVG/图片）或 `插入笔记`（```` ```asterlab ````，走 `docengine` 事务并支持 `Undo`）。
- **流式防抖守卫**：直接利用 `mygo/ui/markdown.CodeBlockView` 的 `Open` 绑定——围栏未闭合前（`Open == true`）不反复重排复杂图形，仅以平滑代码块或轻量占位流式显示；围栏闭合瞬间升级为原生组件（SVG 视情况支持安全增量刷新）。
- **零报错优雅降级**：若 YAML 语法不全或 SVG 损坏，**绝不弹出红色错误墙或中断聊天**，自动回退为标准 `DefaultCodeBlock` 并以克制次级灰字标注原因。

### 4.2 Tern 格式覆盖全量盘点与 AsterLab 取舍矩阵

| Tern 支持的聊天格式 | 实现机制（MyGo `v1.0.0-beta.14` 落地方式） | AsterLab 决策 | 科研场景价值与取舍理由 |
|---|---|---|---|
| **Pluggable Embed（Tern `embed.rs`）→ ```` ```asterlab ```` / ```` ```asterml ````** | `markdown.Options.Code["asterlab"]` 调用 `AsterCore/vizui` 原生块渲染 | **必做（P0 核心）** | 孔板、配液、稀释、PCR、凝胶、日程在聊天里所见即所得，一键落盘进当前 `.asterml` 笔记 |
| **Raw SVG 围栏（```` ```svg ````）** | `markdown.Options.Code["svg"]` 原生矢量绘制 + 暗/亮模式自动底板适配 + 点击放大灯箱 + 源码切换 | **必做（P0 核心）** | 现代 LLM 手写 SVG 能力极强，天然覆盖实验流程图、信号通路示意图、装置简图等"未预设组件"，彻底替代 69 组件 DSL |
| **LaTeX 数学公式（`$...$`、`$$...$$`、```` ```math ```` / ```` ```latex ````）** | `markdown.Options.Math` + `Options.InlineMath`（基线对齐，选区复制还原 `$tex$`） | **必做（P0 核心）** | 浓度推导、4PL 方程、动力学公式与统计学表达刚需 |
| **Unified Diff（```` ```diff ````）** | `markdown.Options.Code["diff"]` 复用现有 `editor.ParsePatch`（支持行内语义着色与统一/分栏切换） | **必做（P0）** | 笔记修订、SOP 版本对比与 `edit` 提案预览 |
| **Markdown 表格 & CSV/TSV（```` ```csv ```` / ```` ```tsv ````）** | GFM 表格原生渲染 + `Options.Code["csv"/"tsv"]` 紧凑可横向滚动数据表 | **必做（P1）** | 酶标仪原始读数预览、试剂对照表、实验分组矩阵 |
| **提示框（Obsidian Callout `> [!NOTE]`/`[!WARNING]`/`[!CAUTION]`）** | `markdown.Options.Block` 拦截引用块首行 `[!KIND]`，渲染为克制单侧色条提示块 | **必做（P1）** | 比 Tern 的私有 `:::callout` 更契合纯白纸 Markdown 与 Obsidian 生态，粘贴进笔记无缝通用 |
| **引用芯片与源码/笔记跳转（Citations + `file:line`）** | `Options.Preview` 悬停预览卡 + `LinkIcon` + `LinkColor` + `CodeLink` + `OnLink` | **必做（P1）** | 原生承接 `doi://`、`pmid://`、`vault://`、`pantry://` 证据芯片与 `exp.asterml:L42` 点击直跳 |
| **侧通道媒体与产物卡片（Tern `media` / `tern-media.ts`）** | `Options.LoadImage` 异步解码 + 会话相对 URI（`media://` / `./assets/`）；图片（PNG/JPG/WebP/SVG）原位可放大预览；PDF/独立 `.html` 渲染为附件卡片（点一下用系统默认应用/浏览器打开） | **必做（P0/P1）** | `eval` 运行 Python/R 产出的 Matplotlib/Seaborn 高质量科研图、热图或高自由度交互 HTML 报告直接呈现在聊天流，且**不把 Base64 塞进 LLM 上下文** |
| **Mermaid / Graphviz（```` ```mermaid ```` / ```` ```dot ````）** | 待评估（仅在存在零 JS/零 Chromium 的轻量纯 Go 布局器时引入） | **延后 / 可选** | 多数科研示意图用 ```` ```svg ```` 或 `eval` 产图更精准美观；不为流程图引入重型 JS 运行时 |
| **非标准排版指令（`:::tabs` / `:::columns` / `:::cards` / `:::stats` / `:::steps`）** | — | **明确不做** | 破坏纯 Markdown 通用性，违背反膨胀铁律；列表、表格与标准标题足以表达结构 |
| **TikZ 编译器、3D 模型（`obj/stl/gltf/usd`）、音视频播放器、内嵌 WebView、Luau 插件运行时、TSP 终端转义** | — | **明确不做** | 重型非核心依赖，严重违背轻量化与反膨胀原则 |

---

## 5. 三阶段演进路线

1. **Phase 1 · 瘦身与止损（随 Harness Wave A / P0 同步）**：
   - 从 `AsterNous` 工具层摘除 `viz` 工具与 `InteractiveSceneJSONSchema`（释放 ~2.5K–3K 冷前缀 tokens）；
   - 标记 `asterviz` 旧场景编排文件与 `vizui/scene_card.go` 为 `Deprecated`，确保 `AsterLab` 现有全部 `.asterml` 原生块与单测不受影响；
   - 在 `AsterNous/ui` 落地首批围栏处理器：```` ```asterlab ````（调用 `vizui` 原生块 + 一键插入笔记）、```` ```svg ````（矢量预览 + 暗亮底板 + 源码切换）、```` ```diff ```` 与 `eval` 侧通道 PNG/SVG/HTML 媒体卡片。
2. **Phase 2 · 聊天多格式体验完善（P1）**：
   - 抽离 `AsterCore/vizui/chatfence` 统一封装 `mygo/ui/markdown.Options`（供 `AsterNous/ui` 独立运行与 `AsterLab` 嵌入式聊天共用）；
   - 补齐 `csv`/`tsv` 表格围栏、Obsidian `> [!NOTE]` Callout、`doi://`/`pmid://`/`vault://` 悬停预览卡（`Options.Preview`）与灯箱放大（Zoom Overlay）。
3. **Phase 3 · 跨端统一与彻底清理（P2）**：
   - 验证桌面宽屏、侧栏停靠（`400px`）与移动端（`402×874`）三态下全部 `vizui` 原生块与聊天多格式图框的像素一致性；
   - 确认零调用方后删除已废弃的 69 组件 JSON Scene DSL 历史遗留代码。
