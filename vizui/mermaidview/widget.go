package mermaidview

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterCore/mermaid"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	DefaultDirectionBreakpoint = float32(540)
	minZoom                    = float32(0.25)
	maxZoom                    = float32(6.0)
	zoomStep                   = float32(1.25)
	defaultMinH                = float32(120)
	defaultMaxH                = float32(560)
)

// State holds reactive UI state for an interactive Mermaid vector viewer card.
// Keep one State instance per block ordinal/key so zoom, pan, hover, and
// AutoDirection lock stay stable across theme changes and parent repaints.
type State struct {
	ID                     string
	Source                 string
	ThemeName              string // Optional explicit theme name (Light/Warm/Dark/OLED); empty tracks tok
	ShowDotGrid            bool
	AssetsDir              string // Fallback PNG export directory (defaults to "assets")
	ForceClipboardFallback bool   // Forces PNG file fallback (for testing/unsupported hosts)
	ReadOnly               bool
	HideToolbar            bool    // Hides overlay toolbar when host frame (e.g. chatfence) owns header actions
	MaxWidth               float32 // Optional layout MaxWidth hint
	ContainerWidth         float32 // Optional explicit container width override (0 = auto-measure)
	DirectionBreakpoint    float32 // Width below which LR/RL flips to TD (0 defaults to 540)
	MinHeight              float32
	MaxHeight              float32
	Engine                 *mermaid.Engine

	Zoom          *ui.Signal[float32]
	PanX          *ui.Signal[float32]
	PanY          *ui.Signal[float32]
	Hovered       *ui.Signal[bool]
	HoverNode     *ui.Signal[int]
	ShowSource    *ui.Signal[bool]
	AutoDirection *ui.Signal[bool] // Enables Pele-style LR/RL -> TD flip on narrow containers (default true)
	AutoFlipped   *ui.Signal[bool] // True when the active SceneGraph was auto-flipped to TD

	OnEditSource func()
	OnExpand     func(sg *mermaid.SceneGraph, pal mermaid.Palette)
	OnToast      func(msg string)

	// Internal pointer drag-to-pan session state (non-reactive for 120fps drag)
	containerWSig *ui.Signal[float32]
	dragging      bool
	dragLastX     float32
	dragLastY     float32
	lastBoxW      float32
	lastBoxH      float32
}

// NewState initializes an interactive Mermaid viewer state for source.
func NewState(id, source string) *State {
	return &State{
		ID:                  id,
		Source:              source,
		AssetsDir:           "assets",
		DirectionBreakpoint: DefaultDirectionBreakpoint,
		MinHeight:           defaultMinH,
		MaxHeight:           defaultMaxH,
		Zoom:                ui.NewSignal(float32(1)),
		PanX:                ui.NewSignal(float32(0)),
		PanY:                ui.NewSignal(float32(0)),
		Hovered:             ui.NewSignal(false),
		HoverNode:           ui.NewSignal(-1),
		ShowSource:          ui.NewSignal(false),
		AutoDirection:       ui.NewSignal(true),
		AutoFlipped:         ui.NewSignal(false),
		containerWSig:       ui.NewSignal(float32(0)),
	}
}

func (st *State) ensureSignals() {
	if st.Zoom == nil {
		st.Zoom = ui.NewSignal(float32(1))
	}
	if st.PanX == nil {
		st.PanX = ui.NewSignal(float32(0))
	}
	if st.PanY == nil {
		st.PanY = ui.NewSignal(float32(0))
	}
	if st.Hovered == nil {
		st.Hovered = ui.NewSignal(false)
	}
	if st.HoverNode == nil {
		st.HoverNode = ui.NewSignal(-1)
	}
	if st.ShowSource == nil {
		st.ShowSource = ui.NewSignal(false)
	}
	if st.AutoDirection == nil {
		st.AutoDirection = ui.NewSignal(true)
	}
	if st.AutoFlipped == nil {
		st.AutoFlipped = ui.NewSignal(false)
	}
	if st.containerWSig == nil {
		st.containerWSig = ui.NewSignal(float32(0))
	}
	if st.AssetsDir == "" {
		st.AssetsDir = "assets"
	}
	if st.DirectionBreakpoint <= 0 {
		st.DirectionBreakpoint = DefaultDirectionBreakpoint
	}
	if st.MinHeight <= 0 {
		st.MinHeight = defaultMinH
	}
	if st.MaxHeight <= 0 {
		st.MaxHeight = defaultMaxH
	}
}

func (st *State) engine() *mermaid.Engine {
	if st.Engine != nil {
		return st.Engine
	}
	return DefaultEngine()
}

func safeCurrent() (c *ui.Context) {
	defer func() {
		if recover() != nil {
			c = nil
		}
	}()
	return ui.Current()
}

func (st *State) effectiveContainerWidth(measured float32) float32 {
	if st.ContainerWidth > 0 {
		return st.ContainerWidth
	}
	if measured > 0 {
		return measured
	}
	if c := safeCurrent(); c != nil {
		if sz := c.Size().Peek(); sz.Width > 0 {
			return sz.Width
		}
	}
	return 0
}

// CompileForWidth compiles st.Source using native Pele responsive AutoDirection inside AsterCore/mermaid.
// Returns the immutable SceneGraph, whether direction was auto-flipped, and any compile error.
func (st *State) CompileForWidth(containerW float32, autoDir bool) (*mermaid.SceneGraph, bool, error) {
	if st == nil {
		return nil, false, mermaid.ErrUnsupportedDiagram
	}
	st.ensureSignals()
	sg, err := st.engine().Compile(st.Source, mermaid.LayoutOptions{
		MaxWidth:            st.MaxWidth,
		ContainerWidth:      containerW,
		AutoDirection:       autoDir,
		DirectionBreakpoint: st.DirectionBreakpoint,
	})
	flipped := sg != nil && sg.AutoFlipped
	return sg, flipped, err
}

// Compile returns the cached immutable SceneGraph for st.Source using current AutoDirection state.
func (st *State) Compile() (*mermaid.SceneGraph, error) {
	if st == nil {
		return nil, mermaid.ErrUnsupportedDiagram
	}
	st.ensureSignals()
	cw := st.effectiveContainerWidth(st.containerWSig.Peek())
	sg, flipped, err := st.CompileForWidth(cw, st.AutoDirection.Peek())
	if st.AutoFlipped.Peek() != flipped {
		st.AutoFlipped.Set(flipped)
	}
	return sg, err
}

// ResolvePalette returns the active Mermaid Palette without recomputing layout.
func (st *State) ResolvePalette(tok tokens.Tokens) mermaid.Palette {
	if st != nil && strings.TrimSpace(st.ThemeName) != "" {
		return mermaid.ThemeByName(st.ThemeName)
	}
	return PaletteFromTokens(tok)
}

// ResetView restores zoom to 100% and pan to (0, 0).
func (st *State) ResetView() {
	if st == nil {
		return
	}
	st.ensureSignals()
	st.Zoom.Set(1)
	st.PanX.Set(0)
	st.PanY.Set(0)
}

// ToggleAutoDirection toggles Pele-style responsive vertical flipping for narrow containers.
func (st *State) ToggleAutoDirection() {
	if st == nil {
		return
	}
	st.ensureSignals()
	next := !st.AutoDirection.Peek()
	st.AutoDirection.Set(next)
	st.HoverNode.Set(-1)
	st.ResetView()
}

// ZoomBy multiplies the current zoom level by factor, clamped to [0.25, 6.0].
func (st *State) ZoomBy(factor float32) {
	if st == nil || factor <= 0 {
		return
	}
	st.ensureSignals()
	next := st.Zoom.Peek() * factor
	if next < minZoom {
		next = minZoom
	}
	if next > maxZoom {
		next = maxZoom
	}
	st.Zoom.Set(next)
	if next <= 1.01 {
		st.PanX.Set(0)
		st.PanY.Set(0)
	}
}

func (st *State) notify(c *ui.Context, msg string) {
	if st.OnToast != nil {
		st.OnToast(msg)
		return
	}
	if c != nil {
		c.Toast(msg)
	}
}

// Option configures the convenience RenderView wrapper.
type Option func(*State)

// WithTheme pins a specific Mermaid palette ("light", "warm", "dark", "oled").
func WithTheme(name string) Option { return func(st *State) { st.ThemeName = name } }

// WithDotGrid toggles the subtle 16px porcelain dot-grid canvas pattern.
func WithDotGrid(on bool) Option { return func(st *State) { st.ShowDotGrid = on } }

// WithAssetsDir sets the fallback directory for PNG exports when clipboard image write is unavailable.
func WithAssetsDir(dir string) Option { return func(st *State) { st.AssetsDir = dir } }

// WithOnEditSource hooks the toolbar's source button to expand the raw fence in host editors.
func WithOnEditSource(fn func()) Option { return func(st *State) { st.OnEditSource = fn } }

// WithOnExpand hooks the optional lightbox expand button.
func WithOnExpand(fn func(*mermaid.SceneGraph, mermaid.Palette)) Option {
	return func(st *State) { st.OnExpand = fn }
}

// WithOnToast intercepts toast messages (for AsterLab's Obsidian-style top-right toast host).
func WithOnToast(fn func(string)) Option { return func(st *State) { st.OnToast = fn } }

// WithMaxWidth sets the layout MaxWidth hint passed to mermaid.LayoutOptions.
func WithMaxWidth(w float32) Option { return func(st *State) { st.MaxWidth = w } }

// WithContainerWidth overrides automatic container width measurement.
func WithContainerWidth(w float32) Option { return func(st *State) { st.ContainerWidth = w } }

// WithAutoDirection sets the initial Pele responsive AutoDirection state (default true).
func WithAutoDirection(on bool) Option {
	return func(st *State) {
		st.ensureSignals()
		st.AutoDirection.Set(on)
	}
}

// WithDirectionBreakpoint overrides the width threshold below which LR/RL flips to TD.
func WithDirectionBreakpoint(bp float32) Option {
	return func(st *State) { st.DirectionBreakpoint = bp }
}

// WithReadOnly hides editing affordances while keeping zoom/copy available.
func WithReadOnly(ro bool) Option { return func(st *State) { st.ReadOnly = ro } }

// RenderView compiles source via the shared LRU engine and renders the vector card.
func RenderView(tok tokens.Tokens, source string, opts ...Option) ui.Element {
	st := NewState("mermaid", source)
	for _, opt := range opts {
		if opt != nil {
			opt(st)
		}
	}
	return Render(tok, st)
}

// Render draws an interactive, theme-reactive, responsive Mermaid vector diagram card.
func Render(tok tokens.Tokens, st *State) ui.Element {
	if st == nil {
		return ui.Column()
	}
	st.ensureSignals()
	pal := st.ResolvePalette(tok)
	canvasBg := palColor(pal, mermaid.RoleCanvas)
	borderCol := palColor(pal, mermaid.RoleBorder)

	drawOpts := DrawOptions{
		IncludeBackground: true,
		ShowDotGrid:       st.ShowDotGrid,
		HoverNodeIndex:    -1,
		DimOpacity:        defaultDimOpacity,
		CornerRadius:      float32(tok.PanelRadius),
	}

	rootAttrs := []s.Attr{
		s.Width(s.Fill),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(canvasBg),
		s.BorderWidth(1),
		s.BorderColor(borderCol),
		s.Overflow(s.Clip),
		s.Position(s.Relative),
	}
	if st.HideToolbar {
		rootAttrs = []s.Attr{
			s.Width(s.Fill),
			s.Background(canvasBg),
			s.Overflow(s.Clip),
			s.Position(s.Relative),
		}
		drawOpts.CornerRadius = 0
	}

	root := ui.Column().Key("mermaidview:" + st.ID).Style(rootAttrs...).OnHover(func(in bool) {
		st.Hovered.Set(in)
		if !in {
			st.HoverNode.Set(-1)
			st.dragging = false
		}
	})

	// Track actual root container width (when ContainerWidth override is unset) so
	// narrow drawers (360px) and mobile screens (402px) flip LR/RL -> TD automatically.
	ui.Watch(func() float32 {
		if st.ContainerWidth > 0 {
			return st.ContainerWidth
		}
		if sz := root.Size().Get(); sz.Width > 0 {
			return sz.Width
		}
		if c := ui.Current(); c != nil {
			if wsz := c.Size().Get(); wsz.Width > 0 {
				return wsz.Width
			}
		}
		return 0
	}, func(w, _ float32) {
		if w > 0 && math.Abs(float64(w-st.containerWSig.Peek())) >= 1 {
			st.containerWSig.Set(w)
		}
	})

	type layoutKey struct {
		narrow  bool
		autoDir bool
	}

	root.Children(func() {
		ui.DynamicOn(func() layoutKey {
			cw := st.effectiveContainerWidth(st.containerWSig.Get())
			return layoutKey{
				narrow:  cw > 0 && cw < st.DirectionBreakpoint,
				autoDir: st.AutoDirection.Get(),
			}
		}, func(lk layoutKey) {
			cw := st.effectiveContainerWidth(st.containerWSig.Peek())
			sg, flipped, compileErr := st.CompileForWidth(cw, lk.autoDir)
			if st.AutoFlipped.Peek() != flipped {
				st.AutoFlipped.Set(flipped)
			}

			// Friendly Chinese diagnostic banner if syntax/limit issues exist (never panics or clears source).
			if sg != nil && (sg.HasErrors() || sg.Degraded) {
				renderDiagnosticBanner(tok, sg)
			} else if compileErr != nil && sg == nil {
				renderFallbackErrorBanner(tok, compileErr.Error())
			}

			// Main body: GPU vector canvas or raw Mermaid source view.
			ui.Show(st.ShowSource.Get,
				func() {
					renderSourceView(tok, st.Source)
				},
				func() {
					if sg == nil || len(sg.Primitives) == 0 {
						ui.Box().Style(
							s.Width(s.Fill),
							s.Padding(float32(tok.Spacing16)),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Text("暂无可渲染图形，请检查 Mermaid 语法").Style(
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(tok.TextMuted),
							)
						})
						return
					}

					naturalH := sg.Height
					if naturalH < st.MinHeight {
						naturalH = st.MinHeight
					}
					if naturalH > st.MaxHeight {
						naturalH = st.MaxHeight
					}

					canvas := ui.Box().Key("mermaid-canvas:"+st.ID).Style(
						s.Width(s.Fill),
						s.Height(naturalH),
						s.Cursor(func() s.CursorShape {
							if st.dragging {
								return s.CursorGrabbing
							}
							if st.Zoom.Get() > 1.01 {
								return s.CursorGrab
							}
							if st.HoverNode.Get() >= 0 {
								return s.CursorPointer
							}
							return s.CursorDefault
						}),
					)

					updateHover := func(lx, ly float32) {
						w, h := st.lastBoxW, st.lastBoxH
						if w <= 0 || h <= 0 {
							lb := canvas.LayoutBounds()
							w, h = lb.W, lb.H
						}
						if w <= 0 || h <= 0 {
							return
						}
						tf := ComputeFitTransform(sg, w, h, st.Zoom.Peek(), st.PanX.Peek(), st.PanY.Peek(), true)
						sx, sy := tf.LocalToScene(lx, ly)
						hit := sg.HitTestNode(sx, sy)
						if hit != nil {
							if st.HoverNode.Peek() != hit.NodeIndex {
								st.HoverNode.Set(hit.NodeIndex)
							}
						} else if st.HoverNode.Peek() != -1 {
							st.HoverNode.Set(-1)
						}
					}

					canvas.OnPointerMove(func(x, y float32) {
						if st.dragging {
							return
						}
						updateHover(x, y)
					})

					canvas.OnPointer(func(ev ui.PointerEvent) {
						switch ev.Kind {
						case ui.PointerPress:
							if ev.Button == 0 && st.Zoom.Peek() > 1.01 {
								st.dragging = true
								st.dragLastX = ev.X
								st.dragLastY = ev.Y
							}
						case ui.PointerMove:
							if st.dragging {
								dx := ev.X - st.dragLastX
								dy := ev.Y - st.dragLastY
								st.dragLastX = ev.X
								st.dragLastY = ev.Y
								st.PanX.Set(st.PanX.Peek() + dx)
								st.PanY.Set(st.PanY.Peek() + dy)
								return
							}
							updateHover(ev.X, ev.Y)
						case ui.PointerRelease:
							st.dragging = false
						}
					})

					canvas.OnScroll(func(ev ui.ScrollEvent) bool {
						// Only capture Ctrl/Cmd+Wheel so bare scrolling stays owned by parent editor/doc (XC-2026-005).
						if ev.Mods&(ui.Ctrl|ui.Cmd) == 0 {
							return false
						}
						if ev.DY < 0 {
							st.ZoomBy(1.12)
						} else if ev.DY > 0 {
							st.ZoomBy(1 / 1.12)
						}
						return true
					})

					type drawKey struct {
						zoom      float32
						panX      float32
						panY      float32
						hoverNode int
					}
					ui.Watch(func() drawKey {
						return drawKey{
							zoom:      st.Zoom.Get(),
							panX:      st.PanX.Get(),
							panY:      st.PanY.Get(),
							hoverNode: st.HoverNode.Get(),
						}
					}, func(_, _ drawKey) {
						canvas.Repaint()
					})

					canvas.Draw(func(p *ui.Painter, r ui.Rect) {
						st.lastBoxW = r.W
						st.lastBoxH = r.H
						curZoom := st.Zoom.Peek()
						curPanX := st.PanX.Peek()
						curPanY := st.PanY.Peek()
						curHover := st.HoverNode.Peek()
						curOpts := drawOpts
						curOpts.HoverNodeIndex = curHover
						curOpts.IncludeBackground = false // Root box already painted canvas background.
						tf := ComputeFitTransform(sg, r.W, r.H, curZoom, curPanX, curPanY, true)
						DrawSceneTransformed(p, r, sg, pal, tf, curOpts)
					})
				},
			)

			if st.HideToolbar {
				return
			}

			// Minimal top-right hover toolbar (reacts immediately to hover, source toggle, zoom %, and AutoDirection).
			type toolbarKey struct {
				visible     bool
				showSource  bool
				zoomPct     int
				autoDir     bool
				autoFlipped bool
			}
			toolbarWrap := ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(float32(tok.Spacing8)),
				s.Right(float32(tok.Spacing8)),
			)
			toolbarWrap.Children(func() {
				ui.DynamicOn(func() toolbarKey {
					showSrc := st.ShowSource.Get()
					z := st.Zoom.Get()
					flippedNow := st.AutoFlipped.Get()
					autoNow := st.AutoDirection.Get()
					vis := st.Hovered.Get() || showSrc || math.Abs(float64(z-1)) > 0.01
					return toolbarKey{
						visible:     vis,
						showSource:  showSrc,
						zoomPct:     int(math.Round(float64(z * 100))),
						autoDir:     autoNow,
						autoFlipped: flippedNow,
					}
				}, func(k toolbarKey) {
					if !k.visible {
						return
					}
					isHoriz := sg != nil && (sg.AutoFlipped || sg.EffectiveDirection == mermaid.DirLR || sg.EffectiveDirection == mermaid.DirRL)
					renderToolbar(tok, st, sg, pal, drawOpts, isHoriz && (lk.narrow || k.autoFlipped || !k.autoDir), k.autoDir, k.autoFlipped)
				})
			})
		})
	})

	return root
}

func renderToolbar(
	tok tokens.Tokens,
	st *State,
	sg *mermaid.SceneGraph,
	pal mermaid.Palette,
	drawOpts DrawOptions,
	showDirToggle bool,
	autoDir bool,
	autoFlipped bool,
) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.Padding(float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Surface.Alpha(0.94)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: tok.ShadowAmbient}),
	).Children(func() {
		if !st.ShowSource.Get() {
			toolbarIconBtn(tok, "mermaid-zoom-out:"+st.ID, "缩小", lucide.ZoomOut(), func() {
				st.ZoomBy(1 / zoomStep)
			})
			ui.Text(fmt.Sprintf("%d%%", int(math.Round(float64(st.Zoom.Get()*100))))).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
				s.Padding(0, float32(tok.Spacing4)),
			)
			toolbarIconBtn(tok, "mermaid-zoom-in:"+st.ID, "放大视图", lucide.ZoomIn(), func() {
				st.ZoomBy(zoomStep)
			})
			toolbarIconBtn(tok, "mermaid-reset:"+st.ID, "重置视图", lucide.RotateCcw(), func() {
				st.ResetView()
			})
			if showDirToggle {
				dirLabel := "自动竖排"
				dirAria := "切换布局方向"
				if autoFlipped {
					dirLabel = "锁定横向"
				} else if !autoDir {
					dirLabel = "自动适配"
				}
				toolbarDivider(tok)
				toolbarLabelBtn(tok, "mermaid-dir:"+st.ID, dirAria, dirLabel, lucide.RefreshCw(), func() {
					st.ToggleAutoDirection()
				})
			}
			toolbarDivider(tok)
		}

		if sg != nil && st.OnExpand != nil && !st.ShowSource.Get() {
			toolbarIconBtn(tok, "mermaid-expand:"+st.ID, "放大灯箱", lucide.Maximize2(), func() {
				st.OnExpand(sg, pal)
			})
		}

		if sg != nil {
			toolbarLabelBtn(tok, "mermaid-copy-svg:"+st.ID, "复制 SVG", "SVG", lucide.Copy(), func() {
				c := ui.Current()
				CopySVG(c, sg, pal, drawOpts)
				st.notify(c, "已复制 SVG 矢量源码")
			})
			toolbarLabelBtn(tok, "mermaid-copy-png:"+st.ID, "复制 PNG", "PNG", lucide.Image(), func() {
				c := ui.Current()
				copied, savedPath, err := CopyOrExportPNG(c, sg, pal, drawOpts, st.AssetsDir, st.ForceClipboardFallback)
				if err != nil {
					st.notify(c, "导出 PNG 失败："+err.Error())
					return
				}
				if copied {
					st.notify(c, "已复制 PNG 图片")
				} else {
					st.notify(c, fmt.Sprintf("当前平台不支持图像剪贴板，已导出至 %s", savedPath))
				}
			})
		}

		toolbarDivider(tok)
		srcLabel := "源码"
		srcAria := "切换源码"
		if st.ShowSource.Get() {
			srcLabel = "图形"
			srcAria = "返回图形"
		}
		toolbarLabelBtn(tok, "mermaid-source:"+st.ID, srcAria, srcLabel, lucide.Code(), func() {
			if st.OnEditSource != nil && !st.ReadOnly {
				st.OnEditSource()
				return
			}
			st.ShowSource.Set(!st.ShowSource.Peek())
		})
	})
}

func toolbarDivider(tok tokens.Tokens) {
	ui.Box().Style(
		s.Width(1),
		s.Height(float32(tok.Spacing16)),
		s.Background(tok.HairlineDivider),
		s.NoShrink(true),
	)
}

func toolbarIconBtn(tok tokens.Tokens, key, ariaLabel string, icon *ui.SVG, onClick func()) {
	btn := ui.ButtonBase().Key(key).Label(ariaLabel).KeepFocus().Style(
		s.Padding(float32(tok.Spacing4)),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(tok.SelectedRow)),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		components.IconBoxSized(icon, tok.IconSm, tok.TextMuted)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func toolbarLabelBtn(tok tokens.Tokens, key, ariaLabel, text string, icon *ui.SVG, onClick func()) {
	btn := ui.ButtonBase().Key(key).Label(ariaLabel).KeepFocus().Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(tok.SelectedRow)),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
		s.Cursor(s.CursorPointer),
	).Children(func() {
		components.IconBoxSized(icon, tok.IconSm, tok.TextMuted)
		ui.Text(text).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.FontWeight(s.Medium),
			s.TextColor(tok.Text),
			s.SingleLine(true),
		)
	})
	if onClick != nil {
		btn.OnClick(onClick)
	}
}

func renderDiagnosticBanner(tok tokens.Tokens, sg *mermaid.SceneGraph) {
	var parts []string
	for _, d := range sg.Diagnostics {
		if d.Severity == mermaid.DiagError || sg.Degraded {
			if d.Line > 0 {
				parts = append(parts, fmt.Sprintf("第 %d 行：%s", d.Line, d.Message))
			} else if d.Message != "" {
				parts = append(parts, d.Message)
			}
		}
	}
	msg := strings.Join(parts, "；")
	if msg == "" {
		msg = "图表语法或安全上限触发降级显示"
	}
	renderFallbackErrorBanner(tok, msg)
}

func renderFallbackErrorBanner(tok tokens.Tokens, msg string) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Background(tok.Warning.Alpha(0.10)),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text(msg).Style(
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.WarningText),
		)
	})
}

func renderSourceView(tok tokens.Tokens, src string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		s.Background(tok.RecessedWell),
	).Children(func() {
		ui.Text(src).Selectable().Style(
			s.Font("monospace"),
			s.FontSize(float32(tok.TextMeta)),
			s.TextColor(tok.Text),
			s.Width(s.Fill),
		)
	})
}
