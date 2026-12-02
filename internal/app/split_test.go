package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/marukolibro/Perch/locales"
)

func TestSplitTreeNestedPanesSharedBufferAndCascadeClose(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.go", "package a\n\nfunc one() {}\n")
	writeFile(t, root, "b.go", "package b\n")
	writeFile(t, root, "c.go", "package c\n")
	a, tester := openWorkspace(t, root)
	a.openFile("a.go")
	tester.Frame()

	leftID := a.focusedPane().id
	docA := a.activeDocument()
	firstEditor := docA.editor

	// Clicking Split Right creates a new empty focused island and opens Quick Open.
	if err := tester.Click(locales.MenuSplitRight()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !a.panes.isSplit() || a.panes.leafCount() != 2 {
		t.Fatalf("after Split Right: isSplit=%v leaves=%d", a.panes.isSplit(), a.panes.leafCount())
	}
	rightID := a.focusedPane().id
	if rightID == leftID {
		t.Fatal("Split Right did not move focus to the new pane")
	}
	if a.focusedPane().activeDoc() != nil {
		t.Fatalf("new split pane should start empty, got %v", a.focusedPane().activeDoc())
	}
	if !a.quick.open {
		t.Fatal("Split Right should automatically open Quick Open to choose a file")
	}
	a.hideQuickOpen()

	// Opening the same file a.go in the right pane shares one editor.Buffer
	// across two independent editor.State instances, moving OnDefinition to focus.
	a.openFile("a.go")
	tester.Frame()
	if len(a.documents) != 1 {
		t.Fatalf("duplicate document loaded: len=%d", len(a.documents))
	}
	rightTab := a.focusedPane().activeTab()
	leftTab := a.panes.findLeaf(leftID).activeTab()
	if rightTab.view == nil || leftTab.view == nil || rightTab.view == leftTab.view {
		t.Fatalf("same file in two panes must keep distinct views: left=%p right=%p", leftTab.view, rightTab.view)
	}
	if rightTab.view.Buffer != firstEditor.Buffer || leftTab.view.Buffer != firstEditor.Buffer {
		t.Fatal("two views of the same document did not share Buffer")
	}
	if rightTab.view.OnDefinition == nil || leftTab.view.OnDefinition != nil {
		t.Fatal("definitions did not follow focus to the right pane")
	}

	// Open b.go in the right pane, then split the right pane vertically -> 3 panes!
	a.openFile("b.go")
	tester.Frame()
	a.splitDown()
	a.hideQuickOpen()
	a.openFile("c.go")
	tester.Frame()
	if got := a.panes.leafCount(); got != 3 {
		t.Fatalf("3-pane nested layout leafCount = %d, want 3", got)
	}
	botRightID := a.focusedPane().id

	// Geometric directional navigation moves cleanly across the nested tree.
	a.focusPaneDirection(0, -1) // bottom-right -> top-right
	tester.Frame()
	if a.focusedPane().id != rightID {
		t.Fatalf("focus Up = %d, want top-right %d", a.focusedPane().id, rightID)
	}
	a.focusPaneDirection(-1, 0) // top-right -> left
	tester.Frame()
	if a.focusedPane().id != leftID || a.activeDocument() != docA {
		t.Fatalf("focus Left = pane %d doc %v, want left %d a.go", a.focusedPane().id, a.activeDocument(), leftID)
	}
	a.focusPaneDirection(1, 0) // left -> right side
	tester.Frame()
	if a.focusedPane().id == leftID {
		t.Fatal("focus Right stayed on left pane")
	}

	// Zoom isolates focused pane, second toggle restores all 3 panes.
	a.focusPane(botRightID)
	a.toggleZoomPane()
	tester.Frame()
	if a.panes.zoomed != botRightID {
		t.Fatalf("zoomed = %d, want %d", a.panes.zoomed, botRightID)
	}
	a.toggleZoomPane()
	tester.Frame()
	if a.panes.zoomed != 0 {
		t.Fatalf("zoom did not restore: %d", a.panes.zoomed)
	}

	// Cmd+W closes c.go (last tab in bottom-right) -> cascades to close pane!
	a.closeActiveTab()
	tester.Frame()
	if a.panes.leafCount() != 2 {
		t.Fatalf("closing last tab did not cascade-close pane: leaves=%d", a.panes.leafCount())
	}

	// Empty split pane closes immediately on Cmd+W.
	a.splitRight()
	a.hideQuickOpen()
	tester.Frame()
	if a.panes.leafCount() != 3 {
		t.Fatalf("leaves after third split = %d, want 3", a.panes.leafCount())
	}
	a.closeActiveTab()
	tester.Frame()
	if a.panes.leafCount() != 2 {
		t.Fatalf("Cmd+W on empty split pane did not close it: leaves=%d", a.panes.leafCount())
	}

	// Proportional equalize on 3 columns sets outer=33.33% and inner=50%.
	a.focusPane(rightID)
	a.splitRight()
	a.hideQuickOpen()
	a.equalizePanes()
	if a.panes.root.percent < 32 || a.panes.root.percent > 35 {
		t.Fatalf("3-column outer equalize percent = %.2f, want ~33.33", a.panes.root.percent)
	}
}

func TestCaretWordMarksWholeWordsAroundTheView(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.go", "package a\n\nfunc count() int { return count() + counter }\n")
	a, tester := openWorkspace(t, root)
	a.openFile("a.go")
	tester.Frame()
	d := a.activeDocument()
	d.editor.GoTo(editor.Pos{Line: 2, Col: 6})
	tester.Frame()
	if got := len(d.editor.TextBackgrounds); got != 2 {
		t.Fatalf("marks of count = %d, want 2", got)
	}

	d.editor.Select(0, 7)
	tester.Frame()
	if len(d.editor.TextBackgrounds) != 0 {
		t.Fatal("marks stayed while text is selected")
	}
}

func TestWordAroundAndWholeWordMatches(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		col       int
		wordChars string
		word      string
		found     bool
		matches   []span
	}{
		{name: "inside", line: "a := foo(foo_bar, foo)", col: 6, word: "foo", found: true, matches: []span{{5, 8}, {18, 21}}},
		{name: "after the word", line: "foo.bar", col: 3, word: "foo", found: true, matches: []span{{0, 3}}},
		{name: "number", line: "x = 42", col: 5, found: false},
		{name: "space", line: "a  b", col: 2, found: false},
		{name: "language word characters", line: ".btn-primary .btn", col: 3, wordChars: "-", word: "btn-primary", found: true, matches: []span{{1, 12}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			start, end, found := wordAround(test.line, test.col, test.wordChars)
			if found != test.found {
				t.Fatalf("found = %v, want %v", found, test.found)
			}
			if !found {
				return
			}
			if word := test.line[start:end]; word != test.word {
				t.Fatalf("word = %q, want %q", word, test.word)
			}
			if got := wholeWordMatches(test.line, test.word, test.wordChars); !slices.Equal(got, test.matches) {
				t.Fatalf("matches = %v, want %v", got, test.matches)
			}
		})
	}
}
