package ui

import "github.com/getlantern/systray"

// itemView is the menu row state we last applied. Rows are updated only when
// this changes, so the open tray menu is not rebuilt on every poll.
type itemView struct {
	title    string
	checked  bool
	visible  bool
	disabled bool
	known    bool
}

type menuRow interface {
	SetTitle(string)
	Check()
	Uncheck()
	Show()
	Hide()
	Disable()
	Enable()
}

var _ menuRow = (*systray.MenuItem)(nil)

func applyView(it menuRow, prev, next itemView) itemView {
	next.known = true
	if prev.known &&
		prev.title == next.title &&
		prev.checked == next.checked &&
		prev.visible == next.visible &&
		prev.disabled == next.disabled {
		return prev
	}
	if !next.visible {
		if !prev.known || prev.disabled != next.disabled {
			if next.disabled {
				it.Disable()
			} else if prev.known && prev.disabled {
				it.Enable()
			}
		}
		if !prev.known || prev.visible {
			it.Hide()
		}
		return next
	}
	if !prev.known || !prev.visible {
		it.Show()
	}
	if !prev.known || prev.title != next.title {
		it.SetTitle(next.title)
	}
	if !prev.known || prev.checked != next.checked {
		if next.checked {
			it.Check()
		} else {
			it.Uncheck()
		}
	}
	if !prev.known || prev.disabled != next.disabled {
		if next.disabled {
			it.Disable()
		} else {
			it.Enable()
		}
	}
	return next
}
