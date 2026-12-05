package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestParseStatusWithConflicts(t *testing.T) {
	out := `D     C .dvt
        >   local dir unversioned, incoming dir add upon update
?       .dvt/.build_config_dict
?       .dvt/default.build.auto_1
?       design/test.txt
Summary of conflicts:
  Tree conflicts: 1`

	entries := parseStatus(out)
	found := map[string]rune{}
	for _, e := range entries {
		found[e.Path] = e.Code
	}
	if found[".dvt"] != 'D' {
		t.Fatalf(".dvt code = %q, want D", found[".dvt"])
	}
	if found["design/test.txt"] != '?' {
		t.Fatalf("design/test.txt code = %q, want ?", found["design/test.txt"])
	}
	if len(entries) != 4 {
		t.Fatalf("got %d entries, want 4: %+v", len(entries), entries)
	}
	for _, e := range entries {
		if e.Code == 'S' || e.Code == ' ' {
			t.Fatalf("unexpected summary line parsed as entry: %+v", e)
		}
	}
}

func TestShellQuoteArg(t *testing.T) {
	cases := map[string]string{
		"README.md": "README.md",
		"fix bug":   `"fix bug"`,
		"修复 空格":     `"修复 空格"`,
		"a\"b":      `"a\"b"`,
		"":          `""`,
	}
	for in, want := range cases {
		if got := shellQuoteArg(in); got != want {
			t.Errorf("shellQuoteArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatSVNResultQuotesMessage(t *testing.T) {
	out := formatSVNResult([]string{"commit", "-m", "fix bug", "src/main.c"}, "", nil)
	if !strings.Contains(out, `$ svn commit -m "fix bug" src/main.c`) {
		t.Fatalf("command line not quoted: %q", out)
	}
}

func TestCommitEditorHeight(t *testing.T) {
	cases := map[int]int{
		0: 0, 1: 0, 2: 0,
		3: 2, 5: 2,
		6: 4, 7: 4, 8: 4,
		10: 5, 18: 9,
	}
	for rows, want := range cases {
		if got := commitEditorHeight(rows); got != want {
			t.Errorf("commitEditorHeight(%d) = %d, want %d", rows, got, want)
		}
	}
}

func TestCommitEditorLayoutFor(t *testing.T) {
	tests := []struct {
		editorRows int
		textarea   int
		summary    bool
		spacer     bool
		hint       bool
	}{
		{2, 1, false, false, false},
		{3, 2, false, false, false},
		{4, 2, true, false, false},
		{5, 3, true, false, false},
		{6, 3, true, true, false},
		{7, 3, true, true, true},
		{10, 6, true, true, true},
	}
	for _, tt := range tests {
		l := commitEditorLayoutFor(80, tt.editorRows)
		if l.textareaHeight != tt.textarea || l.showSummary != tt.summary ||
			l.showSpacer != tt.spacer || l.showHint != tt.hint {
			t.Errorf("layout(%d) = %+v, want textarea=%d summary=%v spacer=%v hint=%v",
				tt.editorRows, l, tt.textarea, tt.summary, tt.spacer, tt.hint)
		}
		built := 1 // 按钮行
		if l.showSummary {
			built++
		}
		if l.showSpacer {
			built++
		}
		if l.showHint {
			built++
		}
		if built+l.textareaHeight != tt.editorRows {
			t.Errorf("layout(%d) renders %d rows, want %d", tt.editorRows, built+l.textareaHeight, tt.editorRows)
		}
	}
}

func TestScrollbarCells(t *testing.T) {
	if cells := scrollbarCells(5, 3, 0); len(cells) != 5 {
		t.Fatalf("len = %d, want 5", len(cells))
	}
	for _, c := range scrollbarCells(5, 3, 0) {
		if ansi.Strip(c) != " " {
			t.Fatalf("overflow-free content should render blank cells, got %q", c)
		}
	}

	plain := func(cells []string) []string {
		out := make([]string, len(cells))
		for i, c := range cells {
			out[i] = ansi.Strip(c)
		}
		return out
	}

	top := plain(scrollbarCells(5, 20, 0))
	if len(top) != 5 || top[0] != "█" {
		t.Fatalf("scroll=0 should put thumb on first row, got %v", top)
	}
	if strings.Count(strings.Join(top, ""), "█") != 1 {
		t.Fatalf("thumb should be 1 row, got %v", top)
	}

	bottom := plain(scrollbarCells(5, 20, 15))
	if bottom[4] != "█" {
		t.Fatalf("scroll=max should put thumb on last row, got %v", bottom)
	}

	middle := plain(scrollbarCells(5, 20, 7))
	thumbRows := 0
	for _, c := range middle {
		if c == "█" {
			thumbRows++
		}
	}
	if thumbRows != 1 {
		t.Fatalf("thumb should stay 1 row, got %v", middle)
	}
}

func TestLogTabSwitchKeyM(t *testing.T) {
	newLogModel := func() model {
		m := initialModel()
		m.mode = modeLog
		m.prevTitle = "帮助"
		m.prevBody = "help body"
		return m
	}

	// 新快捷键 m：日志模式下切回变化 tab。
	updated, _ := newLogModel().Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if got := updated.(model); got.mode != modeChanges {
		t.Fatalf("m in log mode: mode = %v, want modeChanges", got.mode)
	}

	// 旧快捷键 C 不再触发 tab 切换。
	updated, _ = newLogModel().Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'C'}})
	if got := updated.(model); got.mode != modeLog {
		t.Fatalf("C in log mode should be ignored, mode = %v, want modeLog", got.mode)
	}
}

func TestRenderFooterCommitPrompt(t *testing.T) {
	m := initialModel()
	m.commitPrompt = true
	m.commitPaths = []string{"Makefile", "README.md"}
	m.statusLine = "输入提交信息，Tab 切换按钮，Esc 取消。"

	out := ansi.Strip(m.renderFooter(140))
	if !strings.Contains(out, "Ctrl+S 直接提交") {
		t.Fatalf("commit footer missing commit help: %q", out)
	}
	if strings.Contains(out, "空格: 选中文件") {
		t.Fatalf("commit footer should not show select-file help: %q", out)
	}
	if !strings.Contains(out, m.statusLine) {
		t.Fatalf("commit footer should keep status line: %q", out)
	}

	// 窄宽度下帮助被截断/隐藏，状态行完整保留。
	narrow := ansi.Strip(m.renderFooter(40))
	if !strings.Contains(narrow, m.statusLine) {
		t.Fatalf("narrow footer should keep full status line: %q", narrow)
	}
	if strings.Contains(narrow, "Ctrl+S 直接提交") {
		t.Fatalf("narrow footer should drop help text: %q", narrow)
	}
}
