package ui

import "testing"

type fakeRow struct {
	calls []string
}

func (f *fakeRow) SetTitle(title string) { f.calls = append(f.calls, "title:"+title) }
func (f *fakeRow) Check()                { f.calls = append(f.calls, "check") }
func (f *fakeRow) Uncheck()              { f.calls = append(f.calls, "uncheck") }
func (f *fakeRow) Show()                 { f.calls = append(f.calls, "show") }
func (f *fakeRow) Hide()                 { f.calls = append(f.calls, "hide") }
func (f *fakeRow) Disable()              { f.calls = append(f.calls, "disable") }
func (f *fakeRow) Enable()               { f.calls = append(f.calls, "enable") }

func TestApplyViewSkipsUnchanged(t *testing.T) {
	row := &fakeRow{}
	next := itemView{title: "Apache", checked: true, visible: true}
	prev := applyView(row, itemView{}, next)
	if len(row.calls) == 0 {
		t.Fatal("first apply should update the row")
	}
	row.calls = nil
	again := applyView(row, prev, next)
	if len(row.calls) != 0 {
		t.Fatalf("unchanged row should not be touched, got %v", row.calls)
	}
	if !again.known || again.title != "Apache" || !again.checked {
		t.Fatalf("state = %+v", again)
	}
}

func TestApplyViewOnlyTogglesCheck(t *testing.T) {
	row := &fakeRow{}
	prev := applyView(row, itemView{}, itemView{title: "Nginx", visible: true, checked: true})
	row.calls = nil
	applyView(row, prev, itemView{title: "Nginx", visible: true, checked: false})
	if len(row.calls) != 1 || row.calls[0] != "uncheck" {
		t.Fatalf("calls = %v", row.calls)
	}
}

func TestApplyViewEnableBeforeHide(t *testing.T) {
	row := &fakeRow{}
	prev := applyView(row, itemView{}, itemView{title: "3 more sites not shown", visible: true, disabled: true})
	row.calls = nil
	applyView(row, prev, itemView{visible: false})
	if len(row.calls) != 2 || row.calls[0] != "enable" || row.calls[1] != "hide" {
		t.Fatalf("calls = %v", row.calls)
	}
}

func TestApplyViewHideOnce(t *testing.T) {
	row := &fakeRow{}
	prev := applyView(row, itemView{}, itemView{title: "php-8.3", visible: true})
	row.calls = nil
	hidden := applyView(row, prev, itemView{visible: false})
	if len(row.calls) != 1 || row.calls[0] != "hide" {
		t.Fatalf("calls = %v", row.calls)
	}
	row.calls = nil
	applyView(row, hidden, itemView{visible: false})
	if len(row.calls) != 0 {
		t.Fatalf("second hide should be skipped, got %v", row.calls)
	}
}
