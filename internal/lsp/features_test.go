package lsp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestParsePublishDiagnostics(t *testing.T) {
	raw := json.RawMessage(`{
		"uri": "file:///tmp/demo/main.go",
		"diagnostics": [
			{
				"range": {"start": {"line": 2, "character": 4}, "end": {"line": 2, "character": 9}},
				"severity": 1,
				"source": "compiler",
				"message": "undefined: foo"
			},
			{
				"range": {"start": {"line": 5, "character": 0}, "end": {"line": 5, "character": 3}},
				"severity": 2,
				"message": "unused variable"
			},
			{
				"range": {"start": {"line": 6, "character": 0}, "end": {"line": 6, "character": 1}},
				"severity": 0,
				"message": "default severity"
			}
		]
	}`)
	filePath, diags, ok := parsePublishDiagnostics(raw)
	if !ok {
		t.Fatal("parsePublishDiagnostics returned ok=false")
	}
	if filePath != filepath.FromSlash("/tmp/demo/main.go") {
		t.Fatalf("path = %q", filePath)
	}
	if len(diags) != 3 {
		t.Fatalf("len(diags) = %d, want 3", len(diags))
	}
	if diags[0].Severity != DiagnosticError || diags[0].Source != "compiler" || diags[0].Message != "undefined: foo" {
		t.Errorf("diags[0] = %+v", diags[0])
	}
	if diags[1].Severity != DiagnosticWarning {
		t.Errorf("diags[1].Severity = %d, want warning", diags[1].Severity)
	}
	if diags[2].Severity != DiagnosticError {
		t.Errorf("diags[2].Severity = %d, want default error", diags[2].Severity)
	}
	if _, _, ok := parsePublishDiagnostics(json.RawMessage(`{"uri":""}`)); ok {
		t.Error("empty URI parsed as ok")
	}
}

func TestParseCompletions(t *testing.T) {
	listRaw := json.RawMessage(`{
		"isIncomplete": false,
		"items": [
			{
				"label": "Println",
				"kind": 3,
				"detail": "func(a ...any) (n int, err error)",
				"documentation": {"kind": "markdown", "value": "Prints with newline."},
				"insertText": "Println(${1:a})$0",
				"insertTextFormat": 2,
				"filterText": "Println"
			},
			{
				"label": "Printf",
				"kind": 3,
				"documentation": "Plain doc",
				"textEdit": {"newText": "Printf(\"%v\")"}
			}
		]
	}`)
	items, err := parseCompletions(listRaw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].Label != "Println" || items[0].Kind != CompletionFunction || !items[0].IsSnippet || items[0].Documentation != "Prints with newline." {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].InsertText != `Printf("%v")` || items[1].Documentation != "Plain doc" || items[1].IsSnippet {
		t.Errorf("items[1] = %+v", items[1])
	}

	arrayRaw := json.RawMessage(`[{"label":"Alpha","kind":6}]`)
	arrayItems, err := parseCompletions(arrayRaw)
	if err != nil || len(arrayItems) != 1 || arrayItems[0].Label != "Alpha" || arrayItems[0].Kind != CompletionVariable {
		t.Fatalf("array parse = %+v, %v", arrayItems, err)
	}

	nullItems, err := parseCompletions(json.RawMessage(`null`))
	if err != nil || len(nullItems) != 0 {
		t.Fatalf("null parse = %+v, %v", nullItems, err)
	}
}

func TestCapabilitiesParsesCompletionProvider(t *testing.T) {
	caps, err := parseCapabilities([]byte(`{"capabilities":{"completionProvider":{"triggerCharacters":["."]}}}`))
	if err != nil || !caps.Completion {
		t.Fatalf("caps = %+v, err = %v", caps, err)
	}
}

func TestCompletionAndDiagnosticsThroughARealServer(t *testing.T) {
	if _, err := findProgram(goServer); err != nil {
		t.Skip("gopls is not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":  "module example.test\n\ngo 1.22\n",
		"util.go": "package main\n\nfunc HelperAlpha() int { return 1 }\n",
		"main.go": "package main\n\nfunc main() {\n\t_ = Helper\n}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pool := NewPool(root)
	defer pool.Close()

	diagCh := make(chan []Diagnostic, 8)
	var once sync.Once
	pool.OnDiagnostics(func(path string, diags []Diagnostic) {
		if filepath.Base(path) == "main.go" && len(diags) > 0 {
			once.Do(func() { diagCh <- diags })
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	doc := Document{Path: filepath.Join(root, "main.go"), Language: "go", Version: 1, Text: files["main.go"]}
	if err := pool.StartServer(ctx, goServer, doc); err != nil {
		t.Fatal(err)
	}
	if !pool.IsRunning(goServer, doc.Path) {
		t.Fatal("expected server to report IsRunning=true")
	}

	// Completions at end of "Helper" on line 3 ("\t_ = Helper")
	items, err := pool.Completion(ctx, goServer, doc, Position{Line: 3, Character: len("\t_ = Helper")})
	if err != nil {
		t.Fatal(err)
	}
	foundHelper := false
	for _, it := range items {
		if it.Label == "HelperAlpha" {
			foundHelper = true
			break
		}
	}
	if !foundHelper {
		t.Errorf("completions did not contain HelperAlpha: got %d items", len(items))
	}

	select {
	case diags := <-diagCh:
		if diags[0].Severity != DiagnosticError {
			t.Errorf("expected error diagnostic for undefined Helper, got %+v", diags[0])
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for publishDiagnostics from gopls")
	}

	pool.DidCloseIfRunning(goServer, doc.Path)
}
