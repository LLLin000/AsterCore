package chatfence

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterCore/vizui/mermaidview"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const mermaidNarrowHeaderBreakpoint = float32(420)

func mermaidKindLabelZH(kind mermaid.DiagramKind) string {
	switch kind {
	case mermaid.DiagramFlowchart:
		return "流程图"
	case mermaid.DiagramSequence:
		return "时序图"
	case mermaid.DiagramState:
		return "状态图"
	case mermaid.DiagramPie:
		return "饼图"
	case mermaid.DiagramGantt:
		return "甘特图"
	case mermaid.DiagramMindmap:
		return "思维导图"
	case mermaid.DiagramClass:
		return "类图"
	case mermaid.DiagramER:
		return "实体关系图"
	case mermaid.DiagramTimeline:
		return "时间线"
	case mermaid.DiagramXYChart:
		return "图表"
	case mermaid.DiagramQuadrant:
		return "象限图"
	case mermaid.DiagramGitGraph:
		return "分支图"
	case mermaid.DiagramSankey:
		return "桑基图"
	case mermaid.DiagramRadar:
		return "雷达图"
	case mermaid.DiagramTreemap:
		return "树图"
	case mermaid.DiagramJourney:
		return "旅程图"
	case mermaid.DiagramKanban:
		return "看板"
	case mermaid.DiagramBlock:
		return "框图"
	case mermaid.DiagramArchitecture:
		return "架构图"
	case mermaid.DiagramPacket:
		return "数据包"
	case mermaid.DiagramC4Context, mermaid.DiagramC4Container, mermaid.DiagramC4Component, mermaid.DiagramC4Dynamic:
		return "系统架构"
	case mermaid.DiagramRequirement:
		return "需求图"
	default:
		return "图示"
	}
}

func isMermaidNarrowHeader(cfg Config) bool {
	if cfg.MermaidContainerWidth > 0 {
		return cfg.MermaidContainerWidth <= mermaidNarrowHeaderBreakpoint
	}
	if c := ui.Current(); c != nil {
		if sz := c.Size().Get(); sz.Width > 0 {
			return sz.Width <= mermaidNarrowHeaderBreakpoint
		}
	}
	return false
}

func renderMermaidFence(b *markdown.CodeBlockView, cfg Config) {
	tok := cfg.Tokens
	if !tok.Text.IsSet() {
		tok = tokens.LightTokens()
	}
	showSource := ui.NewSignal(false)
	inserted := ui.NewSignal(false)
	autoDir := ui.NewSignal(true)
	autoFlipped := ui.NewSignal(false)
	var cachedKey string
	var st *mermaidview.State

	notify := func(c *ui.Context, msg string) {
		if cfg.OnToast != nil {
			cfg.OnToast(msg)
			return
		}
		if c != nil {
			c.Toast(msg)
		}
	}

	ui.Dynamic(func() {
		if b.Open() {
			markdown.DefaultCodeBlock(b)
			return
		}
		src := b.Code()
		if st == nil || cachedKey != src {
			cachedKey = src
			st = mermaidview.NewState("chatfence-mermaid", src)
			st.ShowDotGrid = cfg.MermaidShowDotGrid
			st.AssetsDir = cfg.MermaidAssetsDir
			st.ForceClipboardFallback = cfg.MermaidFallbackPNGOnly
			st.ContainerWidth = cfg.MermaidContainerWidth
			st.HideToolbar = true
			st.ShowSource = showSource
			st.AutoDirection = autoDir
			st.AutoFlipped = autoFlipped
			st.OnToast = cfg.OnToast
			if cfg.OnExpandMermaid != nil {
				onExp := cfg.OnExpandMermaid
				st.OnExpand = func(sg *mermaid.SceneGraph, pal mermaid.Palette) {
					onExp(sg, pal, src)
				}
			}
		} else {
			st.ShowDotGrid = cfg.MermaidShowDotGrid
			st.AssetsDir = cfg.MermaidAssetsDir
			st.ForceClipboardFallback = cfg.MermaidFallbackPNGOnly
			st.ContainerWidth = cfg.MermaidContainerWidth
		}

		// Pre-compile for title badge and header actions (LRU cache hit < 50ns).
		sg, _ := st.Compile()
		pal := st.ResolvePalette(tok)
		title := "流程图"
		if sg != nil {
			if lbl := mermaidKindLabelZH(sg.Kind); lbl != "" {
				title = lbl
			}
			if strings.TrimSpace(sg.Title) != "" {
				title += " · " + strings.TrimSpace(sg.Title)
			}
		}

		drawOpts := mermaidview.DefaultDrawOptions()
		drawOpts.ShowDotGrid = cfg.MermaidShowDotGrid
		hasInsert := cfg.OnInsertMermaidChecked != nil || cfg.OnInsertMermaid != nil
		fenced := "```mermaid\n" + trimTrailingNewline(src) + "\n```"

		triggerInsert := func() {
			if cfg.OnInsertMermaidChecked != nil {
				if cfg.OnInsertMermaidChecked(fenced) {
					inserted.Set(true)
				}
				return
			}
			cfg.OnInsertMermaid(fenced)
			inserted.Set(true)
		}

		triggerCopySVG := func() {
			c := ui.Current()
			svg := sg.ToSVGWithOptions(pal, mermaid.SVGOptions{
				IncludeBackground: drawOpts.IncludeBackground,
				ShowDotGrid:       drawOpts.ShowDotGrid,
			})
			if c != nil {
				c.WriteClipboard(svg)
			}
			notify(c, "已复制 SVG 矢量源码")
		}

		triggerCopyPNG := func() {
			c := ui.Current()
			copied, savedPath, err := mermaidview.CopyOrExportPNG(c, sg, pal, drawOpts, cfg.MermaidAssetsDir, cfg.MermaidFallbackPNGOnly)
			if err != nil {
				notify(c, "导出 PNG 失败："+err.Error())
				return
			}
			if copied {
				notify(c, "已复制 PNG 图片")
			} else {
				notify(c, fmt.Sprintf("当前平台不支持图像剪贴板，已导出至 %s", savedPath))
			}
		}

		if isMermaidNarrowHeader(cfg) {
			renderMermaidNarrowCard(tok, title, showSource, inserted, autoDir, autoFlipped, sg, pal, b, cfg, st, hasInsert, triggerInsert, triggerCopySVG, triggerCopyPNG)
			return
		}

		renderFigureFrame(tok, lucide.Workflow(), title, "mermaid", showSource, b, func() {
			if autoFlipped.Get() || !autoDir.Get() {
				dirLabel := "锁定横向"
				if !autoDir.Get() {
					dirLabel = "自动适配"
				}
				renderQuietHeaderBtn(tok, lucide.RefreshCw(), dirLabel, autoFlipped.Get(), func() {
					st.ToggleAutoDirection()
				})
			}
			if sg != nil && len(sg.Primitives) > 0 && cfg.OnExpandMermaid != nil {
				renderQuietHeaderBtn(tok, lucide.Maximize2(), "放大", false, func() {
					cfg.OnExpandMermaid(sg, pal, src)
				})
			}
			if sg != nil && len(sg.Primitives) > 0 {
				renderCopyHeaderBtn(tok, lucide.Copy(), "SVG", "已复制", func() string {
					return sg.ToSVGWithOptions(pal, mermaid.SVGOptions{
						IncludeBackground: drawOpts.IncludeBackground,
						ShowDotGrid:       drawOpts.ShowDotGrid,
					})
				})
				renderQuietHeaderBtn(tok, lucide.Image(), "PNG", false, triggerCopyPNG)
			}
			if hasInsert {
				lbl := "插入笔记"
				ic := lucide.Plus()
				isDone := inserted.Get()
				if isDone {
					lbl = "已插入"
					ic = lucide.Check()
				}
				renderQuietHeaderBtn(tok, ic, lbl, isDone, triggerInsert)
			}
		}, func() {
			if showSource.Get() {
				markdown.DefaultCodeBlock(b)
				return
			}
			mermaidview.Render(tok, st)
		})
	})
}

// renderMermaidNarrowCard renders a strictly single-line header for narrow 360px
// right drawers / 402px mobile screens: [title] [锁定横向?] [源码] [插入笔记?] [⋯]
// Secondary export actions (SVG / PNG / 放大 / 复制源码) fold neatly into the ⋯ menu.
func renderMermaidNarrowCard(
	tok tokens.Tokens,
	title string,
	showSource *ui.Signal[bool],
	inserted *ui.Signal[bool],
	autoDir *ui.Signal[bool],
	autoFlipped *ui.Signal[bool],
	sg *mermaid.SceneGraph,
	pal mermaid.Palette,
	b *markdown.CodeBlockView,
	cfg Config,
	st *mermaidview.State,
	hasInsert bool,
	triggerInsert func(),
	triggerCopySVG func(),
	triggerCopyPNG func(),
) {
	src := b.Code()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Line2),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(false),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
			s.Background(tok.Fill1.Alpha(0.35)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
		).Children(func() {
			components.IconBoxSized(lucide.Workflow(), tok.IconSm, tok.TextMuted)
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.Text),
				s.Grow(1),
				s.MinWidth(0),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)

			if autoFlipped.Get() || !autoDir.Get() {
				dirLabel := "锁定横向"
				if !autoDir.Get() {
					dirLabel = "自动适配"
				}
				renderCompactHeaderBtn(tok, dirLabel, autoFlipped.Get(), func() {
					st.ToggleAutoDirection()
				})
			}

			srcLabel := "源码"
			if showSource.Get() {
				srcLabel = "预览"
			}
			renderCompactHeaderBtn(tok, srcLabel, showSource.Get(), func() {
				showSource.Set(!showSource.Peek())
			})

			if hasInsert {
				lbl := "插入笔记"
				isDone := inserted.Get()
				if isDone {
					lbl = "已插入"
				}
				renderCompactHeaderBtn(tok, lbl, isDone, triggerInsert)
			}

			moreBtn := ui.ButtonBase().Label("更多操作").Style(
				s.Padding(float32(tok.Spacing4)),
				s.Radius(float32(tok.ControlRadius)),
				s.BorderWidth(0),
				s.Background(s.Transparent),
				s.Hover(s.Background(tok.ElementHover)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				components.IconBoxSized(lucide.Ellipsis(), tok.IconSm, tok.TextMuted)
			})
			moreBtn.PopoverMenuButton(func(m *ui.Menu) {
				if sg != nil && len(sg.Primitives) > 0 && cfg.OnExpandMermaid != nil {
					m.Item("放大").OnClick(func() {
						cfg.OnExpandMermaid(sg, pal, src)
					})
				}
				if sg != nil && len(sg.Primitives) > 0 {
					m.Item("复制 SVG").OnClick(triggerCopySVG)
					m.Item("复制 PNG").OnClick(triggerCopyPNG)
				}
				if b != nil {
					m.Item("复制源码").OnClick(func() {
						if c := ui.Current(); c != nil {
							c.WriteClipboard(trimTrailingNewline(b.Code()))
						}
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Align: s.End},
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Line1))
		if showSource.Get() {
			markdown.DefaultCodeBlock(b)
			return
		}
		mermaidview.Render(tok, st)
	})
}

func renderCompactHeaderBtn(tok tokens.Tokens, label string, active bool, onClick func()) {
	bg := s.Transparent
	fg := tok.TextMuted
	if active {
		bg = tok.Fill2
		fg = tok.Text
	}
	btn := ui.ButtonBase().Label(label).Style(
		s.Align(s.Center),
		s.NoShrink(true),
		s.Padding(float32(tok.Spacing4)*0.75, float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(0),
		s.Hover(s.Background(tok.ElementHover)),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.SingleLine(true),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}
