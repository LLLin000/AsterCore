package vizui

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ComponentBrowserItem describes one insertable scientific component or step.
type ComponentBrowserItem struct {
	Kind     string // "plate" | "group_table" | "seeding" | "ratio_dilution" | "step_heading" | "checklist"
	Title    string
	Subtitle string
	Category string
	Tier     ir.Tier
	Origin   ir.Origin
}

// DefaultWave1BrowserItems returns the canonical blank-notebook scientific component catalog.
func DefaultWave1BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "plate", Title: "96 孔板设计", Subtitle: "框选与多选孔位 · 组别分配与锁定", Category: "实验空间"},
		{Kind: "group_table", Title: "实验分组", Subtitle: "独立实验单位 × 技术复孔与对照", Category: "实验设计"},
		{Kind: "seeding", Title: "细胞计数与接种", Subtitle: "血球计数板实测与双区接种换算", Category: "计算配制"},
		{Kind: "ratio_dilution", Title: "比例工作液配制", Subtitle: "1:N 比例条与工作液总量计算", Category: "计算配制"},
		{Kind: "step_heading", Title: "实验步骤节", Subtitle: "在笔记流中新建带编号实验步骤", Category: "手稿结构"},
		{Kind: "checklist", Title: "操作检查清单", Subtitle: "步骤内可执行验证勾选列表", Category: "手稿结构"},
	}
}

// DefaultWave2BrowserItems returns Wave 2 insertable components (SC-13/24/25/26/28).
func DefaultWave2BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "plate_heatmap", Title: "四状态孔板热图", Subtitle: "读数热度 · 分组排布 · 缺失/溢出/排除", Category: "数据呈现"},
		{Kind: "serial_dilution", Title: "系列稀释梯度", Subtitle: "移液梯度条 · 微体积警报", Category: "计算配制"},
		{Kind: "standard_curve", Title: "标准曲线", Subtitle: "拟合模型 · 定量范围 · 未知反算", Category: "数据呈现"},
		{Kind: "dose_response", Title: "剂量反应 / 动力学", Subtitle: "多臂误差棒 · IC50 汇总与收敛守卫", Category: "数据呈现"},
		{Kind: "data_table", Title: "数据表", Subtitle: "结构化读数表 · 状态标记", Category: "数据呈现"},
	}
}

// DefaultWave3BrowserItems returns Wave 3 histology & imaging components (SC-09/04/21/32).
func DefaultWave3BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "allocation_matrix", Title: "样本–检测矩阵", Subtitle: "独立样本 × 检测靶标与阴性对照隔离", Category: "实验设计"},
		{Kind: "slide_rack", Title: "玻片与染色架", Subtitle: "切片/玻片/滴加区域与抗体面板映射", Category: "实验空间"},
		{Kind: "proportional_timeline", Title: "比例时间线", Subtitle: "真实耗时比例 · 手操作/等待 · 跨天与超时", Category: "手稿结构"},
		{Kind: "image_compare", Title: "多条件图像对照", Subtitle: "分面显微图 · 比例尺校准 · >2MiB 哈希归档", Category: "数据呈现"},
	}
}

// DefaultWave4BrowserItems returns Wave 4 molecular biology components (SC-05/30/23/12).
func DefaultWave4BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "gel_lanes", Title: "电泳凝胶泳道", Subtitle: "SDS-PAGE(kDa)/琼脂糖(bp) 对数刻度 · 孔容阻塞", Category: "实验空间"},
		{Kind: "wb_membrane_cut", Title: "WB 裁膜与条带", Subtitle: "kDa 裁膜安全边距 · 同宿主冲突 · ECL 归档", Category: "数据呈现"},
		{Kind: "thermocycler", Title: "PCR / qPCR 热循环", Subtitle: "升降温总时长 · 热盖阻塞 · 光学采集", Category: "手稿结构"},
		{Kind: "group_mastermix", Title: "Master Mix 配液", Subtitle: "保留加样顺序 · 模板单孔剥离 · 补水守恒", Category: "计算配制"},
	}
}

// DefaultWave5BrowserItems returns Wave 5 complex & longitudinal components (SC-08/18/19/20/22/27).
func DefaultWave5BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "factorial_matrix", Title: "多因素实验设计矩阵", Subtitle: "交叉条件格 · 独立 n 分离 · 随机区组排序", Category: "实验设计"},
		{Kind: "workflow_dag", Title: "多分支流程拓扑 (DAG)", Subtitle: "Fork/Join 并行分支 · 关键路径 · 环路硬阻断", Category: "手稿结构"},
		{Kind: "aliquot_transfer", Title: "1→N 样本分装映射", Subtitle: "死体积计入 · 体积守恒超支硬阻断", Category: "计算配制"},
		{Kind: "qc_gate", Title: "质控决策树 (QC 门控)", Subtitle: "If/Else 条件分支 · 失败触发止损终止", Category: "手稿结构"},
		{Kind: "schedule_calendar", Title: "跨天纵向日程表", Subtitle: "D0 基准锚点 · ±1d 联动下游顺延", Category: "手稿结构"},
		{Kind: "group_compare", Title: "独立样本统计与 ΔΔCt", Subtitle: "单位级 Welch/ANOVA/MW · 防伪重复 · 盲态审计", Category: "数据呈现"},
	}
}

// DefaultWave6BrowserItems returns Wave 6 longtail capabilities (SC-02/03/06/10/15/16/17/29/31/33).
func DefaultWave6BrowserItems() []ComponentBrowserItem {
	return []ComponentBrowserItem{
		{Kind: "cryo_box", Title: "冻存盒与样本架 (9×9)", Subtitle: "81 孔冻存管位置 · ParentSampleID 溯源", Category: "实验空间"},
		{Kind: "culture_dish", Title: "培养皿与 Transwell 小室", Subtitle: "物理生长面积 cm² · Insert_ID 与 TEER", Category: "实验空间"},
		{Kind: "animal_cage", Title: "动物笼位与采样分配", Subtitle: "独立 AnimalID · 笼容伦理上限守卫", Category: "实验空间"},
		{Kind: "randomization_blinding", Title: "分层区组随机与盲码", Subtitle: "分层区组平衡 · 盲码脱敏导出与解盲", Category: "实验设计"},
		{Kind: "centrifuge_calc", Title: "离心转速与 RCF 换算", Subtitle: "转子半径 RPM ↔ ×g · 最高转速警示", Category: "计算配制"},
		{Kind: "molarity_calc", Title: "摩尔与质量体积配液", Subtitle: "MW / mM / % w/v / mg/mL 精确守恒换算", Category: "计算配制"},
		{Kind: "reagent_budget", Title: "试剂与耗材预算校验", Subtitle: "关联试剂库存余量 · 缺口阻断提醒", Category: "计算配制"},
		{Kind: "multilayer_stack", Title: "多层结构截面规划", Subtitle: "涂层/组织厚度 µm · 功能层总厚约束", Category: "手稿结构"},
		{Kind: "quantitative_canvas", Title: "定量二维物理标尺画布", Subtitle: "1:1 mm/µm 标尺 · 未校定禁止物理读数", Category: "数据呈现"},
		{Kind: "conceptual_schematic", Title: "自由概念示意图", Subtitle: "Schematic 非定量事实源插图", Category: "手稿结构"},
	}
}

// DefaultAllBrowserItems returns Wave 1..6 items (35 total covering SC-01..SC-34).
func DefaultAllBrowserItems() []ComponentBrowserItem {
	out := DefaultWave1BrowserItems()
	out = append(out, DefaultWave2BrowserItems()...)
	out = append(out, DefaultWave3BrowserItems()...)
	out = append(out, DefaultWave4BrowserItems()...)
	out = append(out, DefaultWave5BrowserItems()...)
	out = append(out, DefaultWave6BrowserItems()...)
	return out
}

// ComponentBrowserState controls filtering and live insertion of components.
type ComponentBrowserState struct {
	Items        []ComponentBrowserItem
	CustomItems  []ComponentBrowserItem
	ShowAdvanced bool
	Registry     *registry.Registry
	customDefs   []*ir.ComponentDef
	Query        *ui.Signal[string]
	LastKind     string
	OnInsert     func(kind string)
}

func NewComponentBrowserState(onInsert func(kind string)) *ComponentBrowserState {
	return &ComponentBrowserState{
		Items:    DefaultWave1BrowserItems(),
		Query:    ui.NewSignal(""),
		OnInsert: onInsert,
	}
}

func NewWave2ComponentBrowserState(onInsert func(kind string)) *ComponentBrowserState {
	return &ComponentBrowserState{
		Items:    DefaultWave2BrowserItems(),
		Query:    ui.NewSignal(""),
		OnInsert: onInsert,
	}
}

func NewAllComponentBrowserState(onInsert func(kind string)) *ComponentBrowserState {
	return &ComponentBrowserState{
		Items:    DefaultAllBrowserItems(),
		Query:    ui.NewSignal(""),
		OnInsert: onInsert,
	}
}

// BrowserItemsFromRegistry builds picker items from reg.PickerItems(includeAdvanced)
// plus any extra customDefs not already registered in reg.
func BrowserItemsFromRegistry(reg *registry.Registry, customDefs []*ir.ComponentDef, includeAdvanced bool) []ComponentBrowserItem {
	if reg == nil {
		reg = registry.DefaultRegistry()
	}
	defs := reg.PickerItems(includeAdvanced)
	seen := make(map[string]bool, len(defs))
	items := make([]ComponentBrowserItem, 0, len(defs)+len(customDefs))
	for _, d := range defs {
		if d == nil {
			continue
		}
		seen[d.ID] = true
		items = append(items, componentDefToBrowserItem(d))
	}
	for _, cd := range customDefs {
		if cd == nil || seen[cd.ID] {
			continue
		}
		seen[cd.ID] = true
		items = append(items, componentDefToBrowserItem(cd))
	}
	return items
}

func componentDefToBrowserItem(d *ir.ComponentDef) ComponentBrowserItem {
	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = d.ID
	}
	subtitle := strings.TrimSpace(d.Subtitle)
	if subtitle == "" {
		subtitle = strings.TrimSpace(d.Description)
	}
	cat := strings.TrimSpace(d.Category)
	if d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated {
		if cat == "" {
			cat = "自定义组件"
		}
	} else {
		switch d.Tier {
		case ir.TierL2:
			if cat == "" || cat == "scientific_primitive" {
				cat = "科学原语 (L2)"
			}
		case ir.TierL1:
			if cat == "" || cat == "primitive" || cat == "layout" || cat == "control" || cat == "display" || cat == "visual" {
				cat = "基础原语 (L1)"
			}
		default:
			if cat == "" {
				cat = "科学模块"
			}
		}
	}
	return ComponentBrowserItem{
		Kind:     d.ID,
		Title:    title,
		Subtitle: subtitle,
		Category: cat,
		Tier:     d.Tier,
		Origin:   d.Origin,
	}
}

// NewRegistryComponentBrowserState creates a registry-driven picker defaulting to L3 + Custom
// (when includeAdvanced == false). Setting includeAdvanced == true (or toggling SetShowAdvanced)
// additionally reveals L2 scientific primitives and L1 basic UI primitives.
func NewRegistryComponentBrowserState(reg *registry.Registry, customDefs []*ir.ComponentDef, includeAdvanced bool) *ComponentBrowserState {
	if reg == nil {
		reg = registry.DefaultRegistry()
	}
	clonedDefs := make([]*ir.ComponentDef, 0, len(customDefs))
	customItems := make([]ComponentBrowserItem, 0, len(customDefs))
	for _, cd := range customDefs {
		if cd == nil {
			continue
		}
		cp := cd.Clone()
		clonedDefs = append(clonedDefs, cp)
		customItems = append(customItems, componentDefToBrowserItem(cp))
	}
	return &ComponentBrowserState{
		Items:        BrowserItemsFromRegistry(reg, clonedDefs, includeAdvanced),
		CustomItems:  customItems,
		ShowAdvanced: includeAdvanced,
		Registry:     reg,
		customDefs:   clonedDefs,
		Query:        ui.NewSignal(""),
	}
}

// SetShowAdvanced updates the advanced L2/L1 primitive visibility flag and refreshes Items
// when this browser state is backed by a Registry.
func (st *ComponentBrowserState) SetShowAdvanced(show bool) {
	if st == nil {
		return
	}
	st.ShowAdvanced = show
	if st.Registry != nil {
		st.Items = BrowserItemsFromRegistry(st.Registry, st.customDefs, show)
	}
}

// VisibleItems returns the active list of browser items honoring ShowAdvanced and CustomItems.
func (st *ComponentBrowserState) VisibleItems() []ComponentBrowserItem {
	if st == nil {
		return nil
	}
	var base []ComponentBrowserItem
	if st.Registry != nil {
		base = BrowserItemsFromRegistry(st.Registry, st.customDefs, st.ShowAdvanced)
	} else if len(st.Items) > 0 {
		base = append([]ComponentBrowserItem(nil), st.Items...)
	} else {
		base = DefaultWave1BrowserItems()
	}
	if len(st.CustomItems) == 0 {
		return base
	}
	seen := make(map[string]bool, len(base))
	for _, it := range base {
		seen[it.Kind] = true
	}
	for _, ci := range st.CustomItems {
		if !seen[ci.Kind] {
			seen[ci.Kind] = true
			base = append(base, ci)
		}
	}
	return base
}

// RenderComponentBrowser renders a visual thumbnail component picker whose clicks
// invoke OnInsert(item.Kind) directly without any no-op stubs.
func RenderComponentBrowser(tok tokens.Tokens, st *ComponentBrowserState, mobile bool) ui.Element {
	if st == nil {
		return ui.Column()
	}
	if st.Query == nil {
		st.Query = ui.NewSignal("")
	}
	items := st.Items
	if len(items) == 0 {
		items = DefaultWave1BrowserItems()
	}

	advSig := ui.NewSignal(st.ShowAdvanced)

	return ui.Column().Key("w1-component-browser").Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Padding(float32(tok.Spacing16)),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("插入科学组件").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Spacer()
			if st.Registry != nil {
				ui.Dynamic(func() {
					show := advSig.Get()
					toggleLabel := "显示高级原语 (L2/L1)"
					if show {
						toggleLabel = "隐藏高级原语 (L2/L1)"
					}
					tbtn := ui.ButtonBase().Key("w1-cb-toggle-advanced").Label(toggleLabel).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Canvas),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
					).Children(func() {
						ui.Text(toggleLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
					tbtn.OnClick(func() {
						next := !st.ShowAdvanced
						st.SetShowAdvanced(next)
						advSig.Set(next)
					})
				})
			}
			ui.TextInputBase(st.Query).Placeholder("搜索孔板、分组、接种、配液…").Style(
				s.MinWidth(240),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Canvas),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.Text),
			)
		})

		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(st.Query.Get()))
			_ = advSig.Get()
			visible := st.VisibleItems()
			if len(visible) == 0 {
				visible = items
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Stretch), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, item := range visible {
					it := item
					if q != "" {
						hay := strings.ToLower(it.Kind + " " + it.Title + " " + it.Subtitle + " " + it.Category)
						if !strings.Contains(hay, q) {
							continue
						}
					}
					cardW := float32(216)
					if mobile {
						cardW = 166
					}
					btn := ui.ButtonBase().Key("w1-cb-item:"+it.Kind).Label("插入 "+it.Title).Style(
						s.Width(cardW),
						s.MinHeight(112),
						s.Padding(float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Canvas),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
						s.Hover(s.Background(tok.AccentSoftBg), s.BorderColor(tok.Accent.Alpha(0.5))),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
							renderComponentThumb(tok, it.Kind)
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
								if it.Origin == ir.OriginCustom || it.Origin == ir.OriginGenerated {
									geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusProgress(1), geo.WithStatusColor(tok.InfoText), geo.WithStatusLabel("自定义组件"))
								}
								ui.Text(it.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
							})
							ui.Text(it.Subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					})
					btn.OnClick(func() {
						st.LastKind = it.Kind
						if st.OnInsert != nil {
							st.OnInsert(it.Kind)
						}
					})
				}
			})
		})
	})
}

func renderComponentThumb(tok tokens.Tokens, kind string) {
	mid, _, mist := editorialSteelColors(tok)
	pal := tokens.CategoricalPalette(tok.Dark)
	thumbFrame := func(body func()) {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(float32(tok.Spacing32)+float32(tok.Spacing8)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Elevated),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(body)
	}
	barH := float32(tok.Spacing4) * 1.5
	glyphSz := float32(tok.Spacing12)

	switch kind {
	case "group_table":
		thumbFrame(func() {
			geo.DotMatrix(tok, 2, 3, geo.WithRole(geo.DotTreatment), geo.WithDotLabel("实验组"))
			geo.DotMatrix(tok, 1, 3, geo.WithRole(geo.DotControl), geo.WithDotLabel("对照组"))
		})
		return
	case "seeding":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(glyphSz), geo.WithStatusLabel("接种就绪"))
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.34, Color: tok.Accent, Label: "细胞悬液"},
				{Fraction: 0.66, Color: tok.Fill3, Label: "培养基"},
			}, geo.WithRatioHeight(barH), geo.WithOverfill(0.18), geo.WithRatioLabel("细胞接种配比"))
		})
		return
	case "ratio_dilution":
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.18, Color: tok.Accent, Label: "母液"},
				{Fraction: 0.82, Color: tok.Fill3, Label: "稀释液"},
			}, geo.WithRatioHeight(barH), geo.WithOverfill(0.15), geo.WithRatioLabel("比例工作液"))
		})
		return
	case "serial_dilution":
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.34, Color: tok.Accent, Label: "高浓度"},
				{Fraction: 0.26, Color: tok.Accent.Alpha(0.72), Label: "中浓度"},
				{Fraction: 0.22, Color: tok.Accent.Alpha(0.45), Label: "低浓度"},
				{Fraction: 0.18, Color: tok.Fill3, Label: "空白"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("系列稀释梯度"))
		})
		return
	case "standard_curve":
		thumbFrame(func() {
			geo.RangeGauge(tok, 0.56, 0.22, 0.80, geo.WithRangeBounds(0, 1), geo.WithRangeLabel("标准曲线定量区间"))
		})
		return
	case "dose_response":
		thumbFrame(func() {
			geo.RangeGauge(tok, 0.44, 0.16, 0.84, geo.WithOutOfRangeState(geo.RangeIn), geo.WithRangeBounds(0, 1), geo.WithRangeLabel("IC50 响应区间"))
		})
		return
	case "proportional_timeline":
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.18, Color: tok.Accent, Label: "操作"},
				{Fraction: 0.62, Color: tok.Fill3, Label: "等待"},
				{Fraction: 0.20, Color: tok.TextMuted.Alpha(0.65), Label: "收尾"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("比例时间线"))
		})
		return
	case "group_mastermix":
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.25, Color: tok.Accent, Label: "预混液"},
				{Fraction: 0.30, Color: tok.TextMuted.Alpha(0.55), Label: "引物"},
				{Fraction: 0.45, Color: tok.Fill3, Label: "补水"},
			}, geo.WithRatioHeight(barH), geo.WithOverfill(0.10), geo.WithRatioLabel("Master Mix 配液"))
		})
		return
	case "factorial_matrix":
		thumbFrame(func() {
			geo.DotMatrix(tok, 2, 2, geo.WithRole(geo.DotTreatment), geo.WithDotLabel("因素 A"))
			geo.DotMatrix(tok, 2, 2, geo.WithRole(geo.DotControl), geo.WithDotLabel("因素 B"))
		})
		return
	case "workflow_dag":
		thumbFrame(func() {
			geo.StepRail(tok, []geo.StepRailNode{
				{State: geo.StatusDone},
				{State: geo.StatusActive, Progress: 0.6},
				{State: geo.StatusPlanned},
			}, geo.WithStepAxis(geo.AxisHorizontal), geo.WithStepRailLabel("流程拓扑"))
		})
		return
	case "aliquot_transfer":
		thumbFrame(func() {
			geo.DensityMeter(tok, 0.72, geo.WithDensityWidth(float32(tok.Spacing48)), geo.WithDensityHeight(barH), geo.WithDensityColor(tok.Accent), geo.WithDensityLabel("分装余量"))
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.33, Color: tok.Accent, Label: "管 1"},
				{Fraction: 0.33, Color: tok.Accent.Alpha(0.7), Label: "管 2"},
				{Fraction: 0.34, Color: tok.Accent.Alpha(0.45), Label: "管 3"},
			}, geo.WithRatioHeight(barH), geo.WithOverfill(0.12), geo.WithRatioLabel("1→N 分装"))
		})
		return
	case "qc_gate":
		thumbFrame(func() {
			geo.StepRail(tok, []geo.StepRailNode{
				{State: geo.StatusDone},
				{State: geo.StatusActive, Progress: 0.65},
				{State: geo.StatusBlocked},
			}, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("QC 门控链"))
		})
		return
	case "schedule_calendar":
		thumbFrame(func() {
			geo.StepRail(tok, []geo.StepRailNode{
				{State: geo.StatusDone},
				{State: geo.StatusDone},
				{State: geo.StatusActive, Progress: 0.5},
				{State: geo.StatusPlanned},
			}, geo.WithStepAxis(geo.AxisHorizontal), geo.WithStepRailLabel("纵向日程"))
		})
		return
	case "group_compare":
		thumbFrame(func() {
			geo.DotMatrix(tok, 2, 3, geo.WithRole(geo.DotControl), geo.WithDotLabel("独立样本"))
			geo.RangeGauge(tok, 0.64, 0.25, 0.80, geo.WithRangeBounds(0, 1), geo.WithRangeLabel("统计区间"))
		})
		return
	case "checklist":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(glyphSz), geo.WithStatusLabel("已完成"))
			geo.StatusGlyph(tok, geo.StatusActive, geo.WithStatusSize(glyphSz), geo.WithStatusProgress(0.6), geo.WithStatusLabel("进行中"))
			geo.StatusGlyph(tok, geo.StatusPlanned, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("待办"))
			geo.StatusGlyph(tok, geo.StatusDraft, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("草案"))
		})
		return
	case "cryo_box":
		thumbFrame(func() {
			geo.ProgressRing(tok, 0.62, geo.WithProgressStyle(geo.StyleRing), geo.WithProgressSize(float32(tok.Spacing20)), geo.WithProgressLabel("冻存占用"))
			geo.DotMatrix(tok, 2, 3, geo.WithRole(geo.DotTreatment), geo.WithDotLabel("冻存槽位"))
		})
		return
	case "culture_dish":
		c0, c1, c2 := tok.Accent, tok.Accent.Alpha(0.65), tok.TextMuted.Alpha(0.55)
		if len(pal) >= 3 {
			c0, c1, c2 = pal[0], pal[1], pal[2]
		}
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.45, Color: c0, Label: "大皿"},
				{Fraction: 0.35, Color: c1, Label: "小室"},
				{Fraction: 0.20, Color: c2, Label: "孔板"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("生长面积占比"))
		})
		return
	case "animal_cage":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusBlocked, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("笼容警示"))
			geo.DensityMeter(tok, 0.80, geo.WithDensityStyle(geo.DensityDiscrete), geo.WithDensityBars(5), geo.WithDensityWidth(float32(tok.Spacing48)), geo.WithDensityHeight(barH+2), geo.WithDensityColor(tok.Warning), geo.WithDensityLabel("笼容密度"))
		})
		return
	case "randomization_blinding":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusLocked, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("盲态锁定"))
			geo.DotMatrix(tok, 2, 3, geo.WithRole(geo.DotControl), geo.WithDotLabel("区组盲码"))
		})
		return
	case "centrifuge_calc":
		thumbFrame(func() {
			geo.ProgressRing(tok, 0.78, geo.WithProgressStyle(geo.StyleRing), geo.WithProgressSize(float32(tok.Spacing20)), geo.WithProgressLabel("转子负荷"))
			geo.DensityMeter(tok, 0.78, geo.WithDensityWidth(float32(tok.Spacing48)*1.5), geo.WithDensityHeight(barH), geo.WithDensityColor(tok.Accent), geo.WithDensityLabel("转速占比"))
		})
		return
	case "molarity_calc":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(glyphSz), geo.WithStatusLabel("配液就绪"))
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.28, Color: tok.Accent, Label: "溶质"},
				{Fraction: 0.72, Color: tok.Fill3, Label: "溶剂"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("摩尔配液"))
		})
		return
	case "reagent_budget":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDanger, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("库存缺口"))
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.68, Color: tok.Accent, Label: "现有"},
				{Fraction: 0.32, Color: tok.Danger, Label: "缺口"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("库存与需求"))
		})
		return
	case "multilayer_stack":
		c0, c1 := tok.Accent, tok.Warning
		if len(pal) >= 2 {
			c0, c1 = pal[0], pal[1]
		}
		thumbFrame(func() {
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.22, Color: c0, Label: "表层"},
				{Fraction: 0.18, Color: c1, Label: "功能层"},
				{Fraction: 0.60, Color: tok.TextMuted.Alpha(0.45), Label: "基底"},
			}, geo.WithRatioHeight(float32(tok.Spacing8)), geo.WithRatioLabel("多层截面"))
		})
		return
	case "quantitative_canvas":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusSize(glyphSz), geo.WithStatusLabel("已校定"))
			geo.RangeGauge(tok, 0.50, 0.16, 0.84, geo.WithRangeBounds(0, 1), geo.WithRangeLabel("物理标尺"))
		})
		return
	case "conceptual_schematic":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDraft, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("概念示意"))
			geo.StepRail(tok, []geo.StepRailNode{
				{State: geo.StatusDraft},
				{State: geo.StatusDraft},
			}, geo.WithStepAxis(geo.AxisHorizontal), geo.WithStepRailLabel("非定量示意"))
		})
		return
	case "data_table":
		thumbFrame(func() {
			geo.StatusGlyph(tok, geo.StatusDone, geo.WithStatusSize(glyphSz), geo.WithStatusLabel("已录入"))
			geo.RatioBar(tok, []geo.RatioSegment{
				{Fraction: 0.40, Color: tok.Fill3, Label: "列 1"},
				{Fraction: 0.30, Color: tok.Fill2, Label: "列 2"},
				{Fraction: 0.30, Color: tok.Fill3, Label: "列 3"},
			}, geo.WithRatioHeight(barH), geo.WithRatioLabel("数据表"))
		})
		return
	}

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(float32(tok.Spacing32)+float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		switch kind {
		case "plate":
			cellW := (r.W - 16) / 6
			cellH := (r.H - 12) / 3
			for rw := 0; rw < 3; rw++ {
				for cl := 0; cl < 6; cl++ {
					cx := r.X + 8 + (float32(cl)+0.5)*cellW
					cy := r.Y + 6 + (float32(rw)+0.5)*cellH
					wr := ui.Rect{X: cx - 3.5, Y: cy - 3.5, W: 7, H: 7}
					if rw == 1 && cl >= 1 && cl <= 4 && len(pal) > 0 {
						p.Fill(wr, pal[(cl-1)%len(pal)], 3.5)
					} else {
						p.Border(wr, tok.BorderSubtle, 1, 3.5)
					}
				}
			}
		case "plate_heatmap":
			p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 7, W: r.W * 0.3, H: r.H - 14}, mist, 4)
			p.Fill(ui.Rect{X: r.X + 8 + r.W*0.32, Y: r.Y + 7, W: r.W * 0.3, H: r.H - 14}, tok.AccentSoftBg, 4)
			p.Fill(ui.Rect{X: r.X + 8 + r.W*0.64, Y: r.Y + 7, W: r.W * 0.3, H: r.H - 14}, mid, 4)
		case "step_heading":
			ts := p.ShapeText(fmt.Sprintf("%02d", 1), s.FontSize(float32(tok.TextMeta)), 0)
			p.Text(ts, r.X+10, r.Y+8, tok.Accent)
			p.Fill(ui.Rect{X: r.X + 30, Y: r.Y + 12, W: r.W - 44, H: 5}, tok.Text.Alpha(0.25), 2.5)
			p.Fill(ui.Rect{X: r.X + 30, Y: r.Y + 23, W: r.W * 0.5, H: 4}, tok.BorderSubtle, 2)
		case "allocation_matrix":
			for rw := 0; rw < 3; rw++ {
				y := r.Y + 8 + float32(rw)*10
				p.Fill(ui.Rect{X: r.X + 10, Y: y - 2, W: 24, H: 4}, tok.TextMuted, 2)
				for cl := 0; cl < 2; cl++ {
					col := mid
					if len(pal) > 0 {
						col = pal[cl%len(pal)]
					}
					p.Fill(ui.Rect{X: r.X + 44 + float32(cl)*22, Y: y - 3, W: 14, H: 6}, col, 2)
				}
			}
		case "slide_rack":
			for sl := 0; sl < 3; sl++ {
				x := r.X + 10 + float32(sl)*30
				p.Fill(ui.Rect{X: x, Y: r.Y + 8, W: 24, H: 24}, tok.Surface, 3)
				p.Border(ui.Rect{X: x, Y: r.Y + 8, W: 24, H: 24}, tok.BorderStrong, 1, 3)
				col := mid
				if len(pal) > 0 {
					col = pal[sl%len(pal)]
				}
				p.Fill(ui.Rect{X: x + 6, Y: r.Y + 14, W: 12, H: 12}, col, 6)
			}
		case "image_compare":
			for cl := 0; cl < 3; cl++ {
				x := r.X + 10 + float32(cl)*28
				p.Fill(ui.Rect{X: x, Y: r.Y + 8, W: 22, H: 24}, tok.Text, 2)
				p.Fill(ui.Rect{X: x + 10, Y: r.Y + 26, W: 8, H: 2}, tok.Canvas, 1)
			}
		case "gel_lanes":
			for ln := 0; ln < 4; ln++ {
				x := r.X + 10 + float32(ln)*22
				p.Fill(ui.Rect{X: x, Y: r.Y + 7, W: 16, H: 26}, mist, 2)
				p.Fill(ui.Rect{X: x + 2, Y: r.Y + 13 + float32((ln*5)%12), W: 12, H: 3}, tok.Accent, 1)
			}
		case "wb_membrane_cut":
			p.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 7, W: r.W - 20, H: 26}, tok.Surface, 3)
			p.Border(ui.Rect{X: r.X + 10, Y: r.Y + 7, W: r.W - 20, H: 26}, tok.BorderStrong, 1, 3)
			p.Line(r.X+8, r.Y+20, r.X+r.W-8, r.Y+20, 1.5, tok.Danger)
			p.Fill(ui.Rect{X: r.X + 26, Y: r.Y + 12, W: 36, H: 3}, tok.Text, 1)
			p.Fill(ui.Rect{X: r.X + 26, Y: r.Y + 25, W: 28, H: 3}, tok.Text, 1)
		case "thermocycler":
			pt := (&ui.Path{}).MoveTo(r.X+10, r.Y+28).LineTo(r.X+28, r.Y+10).LineTo(r.X+46, r.Y+10).LineTo(r.X+60, r.Y+22).LineTo(r.X+82, r.Y+22).LineTo(r.X+96, r.Y+14)
			p.StrokePath(pt, 1.8, tok.Accent)
		default:
			for row := 0; row < 2; row++ {
				y := r.Y + 10 + float32(row)*14
				p.Border(ui.Rect{X: r.X + 10, Y: y, W: 8, H: 8}, mid, 1.2, 2)
				p.Fill(ui.Rect{X: r.X + 24, Y: y + 2, W: r.W - 40, H: 4}, tok.BorderSubtle, 2)
			}
		}
	})
}
