package gui

import (
	"fmt"
	"math"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) workbenchPaneWidths() (request, response float32) {
	// Predict this frame's layout without changing the splitters' drag state.
	// Their stored spans still describe the last layout during a window resize.
	side, sideState := a.sideSplitPane, a.sideSplit
	side.state = &sideState
	_, _, span := side.resolve(ui.PageBounds().Width - RailWidth)
	if a.workbenchLayout == model.WorkbenchLayoutVertical {
		return span, span
	}
	main, mainState := a.mainSplitHPane, a.mainSplitH
	main.state = &mainState
	request, _, response = main.resolve(span)
	return request, response
}

func (a *App) requestPaneWidth() float32 {
	width, _ := a.workbenchPaneWidths()
	return width
}

const workbenchTabInset = Space2

type workbenchCaption struct {
	label, accessible, badge string
	dot, failure             bool
}

func workbenchTextWidth(label string, size float32) float32 {
	return float32(math.Ceil(float64(ui.Canvas().TextWidthWeight(label, size, gfx.WeightBold))))
}

func (c workbenchCaption) width() float32 {
	m := ui.PageTheme().Metrics
	width := workbenchTextWidth(c.label, m.FontSizeS) + 2*workbenchTabInset
	switch {
	case c.dot:
		return width + 3*Space1
	case c.badge != "":
		cell, _ := ui.Canvas().MonoCellSize(m.FontSizeS-2, 0)
		return width + cell*float32(len(c.badge)) + 3*Space1
	default:
		return width
	}
}

func workbenchTabsWidth[T ~int | ~uint8](captions *[8]workbenchCaption, sections []T) float32 {
	var width float32
	for _, section := range sections {
		width += captions[section].width()
	}
	return width
}

type workbenchTabMenu struct {
	open, focusSelection         bool
	focusedTabs                  [8]gfx.ID
	moreID                       gfx.ID
	failureLabel, failurePattern string
	failureCount                 int
}

// workbenchTabs always keeps the selection, then fills the remaining space in
// strip order. Keeping the allocation independent of hover and menu state makes
// the threshold stable under repeated layout.
func workbenchTabs[T ~int | ~uint8](a *App, row ui.Box, width float32, state *workbenchTabMenu, current *T, sections []T,
	captions *[8]workbenchCaption, moreLabel, failedPattern string, failedSection T, failures int) {
	var widths [8]float32
	var visible [8]bool
	var total float32
	for _, section := range sections {
		widths[section] = captions[section].width()
		total += widths[section]
	}
	moreWidth := ui.PageTheme().Metrics.ControlHeight
	if total > width {
		available := width - moreWidth
		visible[*current] = true
		available -= widths[*current]
		for _, section := range sections {
			if section != *current && widths[section] <= available {
				visible[section] = true
				available -= widths[section]
			}
		}
		if failures > 0 && !visible[failedSection] {
			// The badge belongs to More while Tests is hidden. Make room
			// for it by moving the last visible inactive tabs into the menu.
			moreWidth += captions[failedSection].width() - workbenchTextWidth(captions[failedSection].label, ui.PageTheme().Metrics.FontSizeS) - 2*workbenchTabInset
			available = width - moreWidth
			for _, section := range sections {
				if visible[section] {
					available -= widths[section]
				}
			}
			for i := len(sections) - 1; available < 0 && i >= 0; i-- {
				section := sections[i]
				if section != *current && visible[section] {
					visible[section] = false
					available += widths[section]
				}
			}
		}
		widths[*current] = min(widths[*current], max(0, width-moreWidth))
	} else {
		for _, section := range sections {
			visible[section] = true
		}
		state.open = false
	}
	canvas := ui.Canvas()
	focus := canvas.Focused()
	row.Gap(0).Children(func() {
		focusMore := false
		ui.Row().Gap(0).Shrink(0).FocusGroup(ui.FocusHorizontal).Children(func() {
			for _, section := range sections {
				if !visible[section] {
					focusMore = focusMore || (!focus.IsZero() && focus == state.focusedTabs[section])
					continue
				}
				ui.KeyInt(int(section))
				caption := captions[section]
				tab := ui.TabBase(current, section, caption.accessible).Width(widths[section]).Shrink(0)
				state.focusedTabs[section] = tab.N().ID
				a.workbenchTab(tab, caption, *current == section)
				if section == *current && (state.focusSelection || (total <= width && !focus.IsZero() && focus == state.moreID)) {
					tab.RequestFocus()
					state.focusSelection = false
				}
			}
		})
		if total <= width {
			return
		}
		badge := ""
		if failures > 0 && !visible[failedSection] {
			badge = captions[failedSection].badge
			if state.failureCount != failures || state.failurePattern != moreLabel+failedPattern {
				state.failureCount = failures
				state.failurePattern = moreLabel + failedPattern
				state.failureLabel = moreLabel + ", " + fmt.Sprintf(failedPattern, failures)
			}
			moreLabel = state.failureLabel
		} else {
			state.failureCount = 0
		}
		ui.Key("more")
		button := ui.ButtonBase(moreLabel).Size(moreWidth, TabBarHeight).Shrink(0).Gap(Space1).
			Tooltip(moreLabel).Hover(ui.Look{}.Background(ui.PageTheme().Hover)).
			Focus(ui.Look{}.Ring(2, ui.PageTheme().Ring))
		state.moreID = button.N().ID
		button.Children(func() {
			ui.Icon(icons.Ellipsis).Size(Space4, Space4).Color(ui.PageTheme().MutedForeground)
			if badge != "" {
				workbenchCountBadge(badge, true)
			}
		})
		if focusMore {
			button.RequestFocus()
		}
		if button.Clicked() {
			state.open = !state.open
		}
		ui.Menu(button, &state.open, func(menu *ui.MenuItems) {
			for _, section := range sections {
				if !visible[section] && menu.Item(captions[section].label).Clicked() {
					*current = section
					state.focusSelection = true
				}
			}
		})
	})
}
