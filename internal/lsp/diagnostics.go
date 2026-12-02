package lsp

import "encoding/json"

// DiagnosticSeverity is the severity of a diagnostic in LSP (1..4).
type DiagnosticSeverity int

const (
	DiagnosticError       DiagnosticSeverity = 1
	DiagnosticWarning     DiagnosticSeverity = 2
	DiagnosticInformation DiagnosticSeverity = 3
	DiagnosticHint        DiagnosticSeverity = 4
)

// Diagnostic is one problem reported by a language server for a file.
type Diagnostic struct {
	Range    Range
	Severity DiagnosticSeverity
	Source   string
	Message  string
}

type wirePublishDiagnostics struct {
	URI         string           `json:"uri"`
	Diagnostics []wireDiagnostic `json:"diagnostics"`
}

type wireDiagnostic struct {
	Range    Range              `json:"range"`
	Severity DiagnosticSeverity `json:"severity"`
	Source   string             `json:"source"`
	Message  string             `json:"message"`
}

func parsePublishDiagnostics(params json.RawMessage) (string, []Diagnostic, bool) {
	var wire wirePublishDiagnostics
	if err := json.Unmarshal(params, &wire); err != nil || wire.URI == "" {
		return "", nil, false
	}
	filePath, err := uriToPath(wire.URI)
	if err != nil {
		return "", nil, false
	}
	out := make([]Diagnostic, 0, len(wire.Diagnostics))
	for _, d := range wire.Diagnostics {
		sev := d.Severity
		if sev < DiagnosticError || sev > DiagnosticHint {
			sev = DiagnosticError
		}
		out = append(out, Diagnostic{
			Range:    d.Range,
			Severity: sev,
			Source:   d.Source,
			Message:  d.Message,
		})
	}
	return filePath, out, true
}
