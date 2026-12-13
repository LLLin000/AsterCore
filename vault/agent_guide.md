# AsterLab Vault · AI Agent 协作指南

本目录是 **AsterLab 本地单库（Vault）**，所有实验均为明文 `.asterml`（Markdown + YAML 结构化科学卡片），桌面端每 ~1.2 秒监听目录变更并热刷新。

- `<项目文件夹>/*.asterml`：实验设计与执行单源文档
- `templates/*.asterml`：无日期复用模板；`assets/`：图片与附件
- `.asterlab/pantry.jsonl`：本库独立储藏室台账（JSONL，按 `type + id` 排序）；`.asterlab/pantry-manuals/`：说明书与贴纸

---

## 1. 人类友好排布 5 条原则（让科学家进台一眼能用）

1. **首屏克制 + 因素矩阵**：顶部只放简短 `> [!info] 实验目标`（≤ 2 行）+ 1 张 `group_table`（多因素实验用 `factors: [...]` 声明因子列，质控行留 `condition` 不混入因子矩阵）；长段设计依据与备选路线放入默认折叠 Callout（`> [!note]- 标题` / `> [!tip]- 备选方案`）。
2. **组件优先 & 单一来源（Component First & SSOT）**：优先用 `group_table`、`param_table`、`plate`、`calculator`、`timer`、`attachment`、`data_table` 表达结构化数据；同一参数只在 `param_table` 定义一次，计算器输入行通过 `value: "@param.<key>"` 引用（切勿把 `@param.*` 直接写进 `formula:` 表达式）；不再限制死 5–8 张卡片，按步骤需要就近安放（相邻小卡会自动并排）。
3. **原子化步骤清单**：用 `#@` / `##@` 建步骤骨架（可选 `{#t0}` 锚点），**不必手写数字序号**；每条 `- [ ]` 只承载 **1 个可独立确认的操作动作**（1–2 行内），防呆警示与原理说明移入 `> [!warning]` / `> [!note]-`，不要塞进复选框。
4. **克制粗体 & 短标题短标签**：支持标准 Markdown 与行内/块级 LaTeX（`$...$` / `$$...$$`），暂不支持 Markdown 管道表；**禁止对常规数值、剂量、时间逐个加粗**；模块 `title` 控制在 **2–8 字**（如 `实验分组`、`基准参数`、`共聚焦皿分配`、`处理液换算`、`共聚焦配置`、`CV 定量记录`），避免在标题里用括号堆叠组数/皿数/批次说明，数量与状态由组件元数据自动展示；`param_table` 的 `label` 依托组件标题语境保持简短（如 `OD600`、`成膜体积`、`温度`、`Pinhole`、`Z 步长`、`视野/皿`）。`data_table` 必须按 `independent_n` 预生成全部独立重复行（如 R1–R3），待测值留空或 `null`。
5. **严禁伪造数据、不用老式块 & 轻量化信息保真**：公式列必须写 `value_kind: formula`（列数建议 ≤ 8 列）；不要生成老式 `step` / `workflow` / `assay` / `experiment` / `prose` / `subflow` 块。引入行内活引用或精简文档时，严禁丢失原方案中的孔位/皿位范围、对照处理液（如生长对照加无菌 PBS）、孔板加液量与关键质控操作。

> Callout 折叠语法：`> [!note]- 设计依据`（默认折叠）、`> [!tip]- 备选方案`（默认折叠）、`> [!warning] 关键警示`（默认展开）。
> 行内活引用语法：正文可用 `{{@param.<key>}}`、`{{@calc.<id>.<key>}}`、`{{@timer.<id>}}`、`{{@group.<id>}}`、`{{@plate.<id>:<well>}}` 直接内联显示参数值、计算结果、可点击迷你计时器与孔位分组色。

---

## 2. 7 类核心模块最小可抄 YAML 速查

每份文档以 YAML Frontmatter 开头（`stage`: `planned | in_progress | completed`；模板留空 `scheduled_date`）：

```yaml
---
title: 实验标题
scheduled_date: 2026-11-24
stage: planned
tags: [水凝胶, CFU]
---
```

每个模块必须含 `kind`、文档内唯一 `id` 和 `schema: 1`：

### ① `group_table`（实验分组与因素矩阵）
- `role` 合法值：`control` | `positive_control` | `negative_control` | `blank` | `vehicle` | `treatment` | `reference`
- 多因素实验声明 `factors: [...]` 与行内 `factors: {...}`，质控/空白行只写 `condition` 即可自动分隔到底部质控区：

```asterlab
kind: group_table
id: gt-groups
schema: 1
title: 实验分组
factors: [HAMA, Van, Lys]
rows:
  - {id: g-ctrl, name: Growth, role: control, factors: {HAMA: false, Van: false, Lys: false}, independent_n: 3}
  - {id: g-vl, name: HAMA + Van + Lys, role: treatment, factors: {HAMA: true, Van: "50 ug/mL", Lys: "1 mg/mL"}, independent_n: 3}
  - {id: g-blank, name: 无菌空白对照, role: blank, condition: 无菌培养基（扣本底）}
```

### ② `plate`（孔板 / 培养皿 / 管架）
- `format`: `4 | 6 | 12 | 24 | 48 | 96 | 384`；`topology`: `plate | dish | rack_1d | cohort`
- `roles` 标注 `blank` 后，下方计算器 `@plate.sample_wells` 会自动排除空白孔

```asterlab
kind: plate
id: plate-main
schema: 1
title: 12 孔板排布
format: 12
topology: plate
groups:
  g-ctrl: [A1, A2, A3]
  g-treat: [B1, B2, B3]
roles:
  A4: blank
```

### ③ `param_table`（仅记录需要对照“计划 vs 实测”的关键条件）
```asterlab
kind: param_table
id: pt-cond
schema: 1
title: 关键孵育条件
rows:
  - {key: temp, label: 培养温度, value: 37, unit: Cel}
  - {key: enzyme, label: 胶原酶 II, value: 2, unit: U/mL}
```

### ④ `calculator`（统一 `mode: formula`，支持 LaTeX 与 `@plate.sample_wells` / `@param.<key>`）
- 公式变量下标用单下划线（如 `V_{0}` 对应 `key: V_0`，不要写 `\_`）
- 引用 `param_table` 参数时，在 `input` 行写 `value: "@param.<key>"`，不要把 `@param.*` 直接写进 `formula:` 表达式

```asterlab
kind: calculator
id: calc-mix
schema: 1
title: 预混液配制计算
mode: formula
rows:
  - {key: N, kind: input, label: 有效实验孔数, value: "@plate.sample_wells", unit: "1"}
  - {key: V_0, kind: input, label: 单孔体积, value: "@param.well_vol", unit: uL}
  - {key: r, kind: input, label: 余量比例, value: 0.15, unit: "1"}
  - {key: V_tot, kind: formula, label: 配制总体积, formula: 'N \times V_{0} \times (1 + r)', unit: uL}
```

### ⑤ `timer`（倒计时 / 秒表 / 循环 / 锚点窗口）
- `mode`: `countdown | stopwatch | cycle | window`

```asterlab
kind: timer
id: timer-inc
schema: 1
title: 37 °C 恒温培养
mode: countdown
status: idle
duration: {value: 24, unit: h}
```

### ⑥ `data_table`（实验读数与自动公式表）
- `value_kind` 合法值：`text` | `number` | `categorical` | `formula`（**带 `formula` 的列必须写 `value_kind: formula`**，且公式只引用非公式原始列）

```asterlab
kind: data_table
id: dt-readout
schema: 1
title: 抑菌圈双径记录表
columns:
  - {key: sample, label: 样本, value_kind: text}
  - {key: d1, label: 水平径 d1, value_kind: number, unit: mm}
  - {key: d2, label: 垂直径 d2, value_kind: number, unit: mm}
  - {key: d_avg, label: 平均直径, value_kind: formula, formula: "(d1 + d2) / 2", unit: mm}
rows:
  - {sample: Q1-PBS}
  - {sample: Q2-HAMA}
```

### ⑦ `figure` / `attachment`（SVG 示意图 / 采图网格；日常插图直接用 `![[./assets/图.png]]`）
```asterlab
kind: attachment
id: att-fov
schema: 1
title: 每孔 3 视野采图网格
scope: container_grid
container_ref: plate-main
slots_per_cell: 3
```

---

## 3. UCUM 常用合法单位

- 温度：`Cel`（不要写 `°C`）
- 浓度 / 效价：`g/mL`、`mg/mL`、`ug/mL`、`ng/mL`、`M`、`mM`、`uM`、`nM`、`%`、`% w/v`、`U/mL`、`U`、`CFU/mL`、`cells/mL`、`cells/well`
- 体积 / 质量 / 长度 / 时间 / 仪器：`L`、`mL`、`uL`、`g`、`mg`、`ug`、`mm`、`um`、`nm`、`s`、`min`、`h`、`d`、`AU`、`OD`、`rpm`、`xg`
- 无量纲倍数 / 计数：写 `"1"` 或 `""`（不要写 `"倍"`、`"×"`、`"孔"`）

---

## 4. CLI 校验与离线智能卡片建议

```bash
# 1. 校验语法、模块 Schema、公式列类型与 UCUM 单位（支持库内相对路径或绝对路径）
asterlab asterdoc.validate ./项目目录/实验计划.asterml

# 2. 评估实验就绪度（对照、独立 n、孔板分配等）
asterlab asterdoc.assess ./项目目录/实验计划.asterml

# 3. 离线语义建议与确定性模块编译（可对整文档或单句使用）
asterlab asterdoc.suggest ./项目目录/实验计划.asterml
asterlab asterdoc.suggest --text "37°C 倒置培养 24 h" ./项目目录/实验计划.asterml

# 4. 查看全部 CLI 子命令与语义命令
asterlab --help
asterlab cmd.list
```
