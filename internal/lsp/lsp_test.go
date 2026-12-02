package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestColumnsCountUTF16Units(t *testing.T) {
	line := "a中😀b"
	cases := []struct{ bytes, units int }{{0, 0}, {1, 1}, {4, 2}, {8, 4}, {9, 5}}
	for _, test := range cases {
		if got := UTF16Column(line, test.bytes); got != test.units {
			t.Errorf("UTF16Column(%d) = %d, want %d", test.bytes, got, test.units)
		}
		if got := ByteColumn(line, test.units); got != test.bytes {
			t.Errorf("ByteColumn(%d) = %d, want %d", test.units, got, test.bytes)
		}
	}
}

func TestLocationsOfEveryShape(t *testing.T) {
	cases := map[string]int{
		`null`: 0,
		`[]`:   0,
		`{"uri":"file:///a%20b.go","range":{"start":{"line":1,"character":2},"end":{"line":1,"character":3}}}`:                    1,
		`[{"targetUri":"file:///c.go","targetSelectionRange":{"start":{"line":4,"character":0},"end":{"line":4,"character":1}}}]`: 1,
	}
	for text, want := range cases {
		got, err := parseLocations(json.RawMessage(text))
		if err != nil || len(got) != want {
			t.Errorf("%s gave %+v, %v", text, got, err)
		}
	}
	spaced, err := parseLocations(json.RawMessage(`{"uri":"file:///a%20b.go"}`))
	if err != nil || spaced[0].Path != filepath.FromSlash("/a b.go") {
		t.Errorf("escaped path gave %+v, %v", spaced, err)
	}
}

func TestCapabilitiesOfEveryShape(t *testing.T) {
	cases := []struct {
		result  string
		want    Capabilities
		invalid bool
	}{
		{
			result: `{"capabilities":{"definitionProvider":true,"referencesProvider":false,"hoverProvider":null,"documentSymbolProvider":{}}}`,
			want:   Capabilities{Definition: true, DocumentSymbol: true},
		},
		{
			result: `{"capabilities":{"referencesProvider":{"workDoneProgress":true},"hoverProvider":true,"documentSymbolProvider":false,"workspaceSymbolProvider":null}}`,
			want:   Capabilities{References: true, Hover: true},
		},
		{
			result: `{"capabilities":{"referencesProvider":true,"documentSymbolProvider":true,"workspaceSymbolProvider":{}}}`,
			want:   Capabilities{References: true, DocumentSymbol: true, WorkspaceSymbol: true},
		},
		{result: `{"capabilities":{}}`},
		{result: `{"capabilities":{"hoverProvider":{"workDoneProgress":tru}}}`, invalid: true},
		{result: `{"capabilities":{"referencesProvider":[]}}`, invalid: true},
	}
	for _, tc := range cases {
		got, err := parseCapabilities([]byte(tc.result))
		if got != tc.want || (err != nil) != tc.invalid {
			t.Errorf("%s: got %+v, %v; want %+v, error %t", tc.result, got, err, tc.want, tc.invalid)
		}
	}
}

func TestMissingServerIsNamed(t *testing.T) {
	_, err := Start(context.Background(), Server{Name: "absent", Program: "perch-no-such-server"}, t.TempDir())
	if !errors.Is(err, ErrServerMissing) {
		t.Errorf("started with %v", err)
	}
}

// goProject writes a module whose main.go calls a function of another file.
func goProject(t *testing.T) (string, Document, Position) {
	t.Helper()
	if _, err := findProgram(goServer); err != nil {
		t.Skip("gopls is not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":  "module example.test\n\ngo 1.22\n",
		"util.go": "package main\n\n// Helper is defined here.\nfunc Helper() int { return 1 }\n",
		"main.go": "package main\n\nfunc main() {\n\t_ = Helper()\n}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	document := Document{Path: filepath.Join(root, "main.go"), Language: "go", Version: 1, Text: files["main.go"]}
	return root, document, Position{Line: 3, Character: strings.Index("\t_ = Helper()", "Helper") + 1}
}

func TestConfigurationRefusesWhatItCannotRunSafely(t *testing.T) {
	cases := map[string]string{
		"project file":     `{"languageServers":{"x":{"command":"./server","extensions":[".x"]}}}`,
		"nested path":      `{"languageServers":{"x":{"command":"bin/server","extensions":[".x"]}}}`,
		"no command":       `{"languageServers":{"x":{"extensions":[".x"]}}}`,
		"no extensions":    `{"languageServers":{"x":{"command":"server"}}}`,
		"bad extension":    `{"languageServers":{"x":{"command":"server","extensions":["x"]}}}`,
		"unknown field":    `{"languageServers":{"x":{"command":"server","extensions":[".x"],"comand":"y"}}}`,
		"shared extension": `{"languageServers":{"x":{"command":"a","extensions":[".x"]},"y":{"command":"b","extensions":[".X"]}}}`,
	}
	for name, text := range cases {
		file := filepath.Join(t.TempDir(), "language-servers.json")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadCustom(file); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%s: loaded with %v", name, err)
		}
	}
}

func TestCustomLanguageTakesOverItsExtensions(t *testing.T) {
	file := filepath.Join(t.TempDir(), "language-servers.json")
	text := `{"languageServers":{"mine":{"name":"Mine","command":"mine-ls","extensions":[".GO",".mine"],"languageId":"minelang"}}}`
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	custom, err := LoadCustom(file)
	if err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry(custom, []string{"mine"})
	language, identifier, found := registry.Match("/project/main.go")
	if !found || language.ID != "mine" || identifier != "minelang" || language.Server.Program != "mine-ls" {
		t.Errorf("matched %+v as %q", language, identifier)
	}
	if registry.Enabled("mine") || !registry.Enabled("go") {
		t.Error("the wrong language is turned off")
	}
}

func TestServerWorksFromTheNearestMarker(t *testing.T) {
	nested, document, position := goProject(t)
	project := filepath.Dir(nested)
	server := goServer
	server.RootMarkers = []string{"go.mod"}
	if got := serverRoot(project, document.Path, server.RootMarkers); got != nested {
		t.Fatalf("root %q, want %q", got, nested)
	}
	pool := NewPool(project)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	found, err := pool.Definition(ctx, server, document, position)
	if err != nil || len(found) == 0 || filepath.Base(found[0].Path) != "util.go" {
		t.Errorf("found %+v, %v", found, err)
	}
}

func TestDefinitionThroughARealServer(t *testing.T) {
	root, document, position := goProject(t)
	pool := NewPool(root)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if _, running, err := pool.DocumentSymbolsIfRunning(ctx, goServer, document); err != nil || running || pool.Running() != 0 {
		t.Fatalf("passive lookup without a running server: running %t, error %v", running, err)
	}

	found, err := pool.Definition(ctx, goServer, document, position)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || filepath.Base(found[0].Path) != "util.go" || found[0].Range.Start.Line != 3 {
		t.Fatalf("found %+v", found)
	}
	client, running := pool.runningClient(goServer, root)
	if !running {
		t.Fatal("gopls is not running after the definition request")
	}
	want := Capabilities{Definition: true, References: true, Hover: true, DocumentSymbol: true, WorkspaceSymbol: true, Completion: true}
	if client.capabilities != want {
		t.Errorf("gopls capabilities = %+v, want %+v", client.capabilities, want)
	}

	document.Version = 2
	document.Text = "package main\n\nfunc local() {}\n\nfunc main() {\n\tlocal()\n}\n"
	found, err = pool.Definition(ctx, goServer, document, Position{Line: 5, Character: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || filepath.Base(found[0].Path) != "main.go" || found[0].Range.Start.Line != 2 {
		t.Errorf("after an unsaved edit found %+v", found)
	}

	pool.CloseIdle(time.Hour)
	if pool.Running() != 1 {
		t.Error("a server in use left")
	}
	pool.CloseIdle(0)
	if pool.Running() != 0 {
		t.Error("an idle server stayed")
	}
}

func TestDefinitionWithWorkspacePathAliasThroughARealServer(t *testing.T) {
	root, document, position := goProject(t)
	if runtime.GOOS == "windows" {
		document.Path = filepath.Join(root, "MAIN.go")
		root = strings.ToUpper(root)
	}
	pool := NewPool(root)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	found, err := pool.Definition(ctx, goServer, document, position)
	if err != nil || len(found) != 1 || filepath.Base(found[0].Path) != "util.go" || found[0].Range.Start.Line != 3 {
		t.Fatalf("definition through %q from %q: %+v, %v", root, document.Path, found, err)
	}
}

func TestHoverAndReferencesThroughARealServer(t *testing.T) {
	root, document, position := goProject(t)
	pool := NewPool(root)
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if _, asked, err := pool.HoverIfRunning(ctx, goServer, document, position); asked || err != nil {
		t.Fatalf("a hover asked a server that was not running: asked %v, error %v", asked, err)
	}
	found, err := pool.References(ctx, goServer, document, position)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	for _, location := range found {
		files[filepath.Base(location.Path)] = true
	}
	if len(found) != 2 || !files["util.go"] || !files["main.go"] {
		t.Errorf("references %+v", found)
	}

	hover, asked, err := pool.HoverIfRunning(ctx, goServer, document, position)
	if err != nil || !asked {
		t.Fatalf("hover: asked %v, error %v", asked, err)
	}
	if !strings.Contains(hover.Markdown, "func Helper() int") || !strings.Contains(hover.Markdown, "Helper is defined here.") {
		t.Errorf("hover %q", hover.Markdown)
	}
}

func TestHoverOfEveryShape(t *testing.T) {
	cases := map[string]string{
		`null`: "",
		`{"contents":{"kind":"markdown","value":"**x**"}}`:            "**x**",
		`{"contents":{"kind":"plaintext","value":"a < b"}}`:           "```text\na < b\n```",
		`{"contents":"plain"}`:                                        "plain",
		`{"contents":[{"language":"go","value":"var x int"},"Doc."]}`: "```go\nvar x int\n```\n\nDoc.",
	}
	for answer, want := range cases {
		hover, err := parseHover([]byte(answer))
		if err != nil || hover.Markdown != want {
			t.Errorf("%s: got %q, %v; want %q", answer, hover.Markdown, err, want)
		}
	}
}

func TestProgramNamesOnEachPlatform(t *testing.T) {
	cases := []struct {
		goos    string
		program string
		want    []string
	}{
		{"darwin", "gopls", []string{"gopls"}},
		{"linux", "gopls", []string{"gopls"}},
		{"windows", "gopls", []string{"gopls.exe", "gopls.cmd"}},
		{"windows", "tool.CMD", []string{"tool.CMD"}},
	}
	for _, test := range cases {
		if got := programNames(test.goos, test.program, ".EXE;.CMD"); !slices.Equal(got, test.want) {
			t.Errorf("%s %s: %v", test.goos, test.program, got)
		}
	}
}

func TestToolFoldersOnWindows(t *testing.T) {
	env := map[string]string{"APPDATA": "/appdata"}
	folders := toolFolders("windows", "/home", func(key string) string { return env[key] })
	for _, want := range []string{filepath.Join("/appdata", "npm"), filepath.Join("/home", "scoop", "shims"), filepath.Join("/home", "go", "bin")} {
		if !slices.Contains(folders, want) {
			t.Errorf("%q is missing from %q", want, folders)
		}
	}
	if slices.Contains(folders, "/opt/homebrew/bin") {
		t.Errorf("Windows looks in Homebrew's folder: %q", folders)
	}
}

func TestURIsOfWindowsPaths(t *testing.T) {
	uri := pathToURI("C:/src/my app/main.go")
	if uri != "file:///C:/src/my%20app/main.go" {
		t.Errorf("URI %q", uri)
	}
	for _, from := range []string{uri, "file:///c%3A/src/my%20app/main.go"} {
		path, err := uriToPath(from)
		if err != nil || !strings.EqualFold(filepath.ToSlash(path), "C:/src/my app/main.go") {
			t.Errorf("%q became %q, %v", from, path, err)
		}
	}
	if got := pathToURI("/Users/a/main.go"); got != "file:///Users/a/main.go" {
		t.Errorf("Unix URI %q", got)
	}
}

func TestInstallCommandsFollowThePlatform(t *testing.T) {
	clangd := installs{darwin: "brew install llvm", linux: "sudo apt install clangd", windows: "winget install LLVM.LLVM"}
	if clangd.on("windows") != "winget install LLVM.LLVM" || clangd.on("freebsd") != "sudo apt install clangd" {
		t.Errorf("clangd installs as %q on Windows", clangd.on("windows"))
	}
	if (installs{darwin: "brew install zls"}).on("linux") != "" {
		t.Error("Linux is offered a Homebrew command")
	}
}
