package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// CompletionKind is a subset of LSP CompletionItemKind values.
type CompletionKind int

const (
	CompletionText          CompletionKind = 1
	CompletionMethod        CompletionKind = 2
	CompletionFunction      CompletionKind = 3
	CompletionConstructor   CompletionKind = 4
	CompletionField         CompletionKind = 5
	CompletionVariable      CompletionKind = 6
	CompletionClass         CompletionKind = 7
	CompletionInterface     CompletionKind = 8
	CompletionModule        CompletionKind = 9
	CompletionProperty      CompletionKind = 10
	CompletionKeyword       CompletionKind = 14
	CompletionSnippet       CompletionKind = 15
	CompletionEnum          CompletionKind = 13
	CompletionConstant      CompletionKind = 21
	CompletionStruct        CompletionKind = 22
	CompletionTypeParameter CompletionKind = 25
)

// CompletionItem is one suggestion returned by textDocument/completion.
type CompletionItem struct {
	Label         string
	Kind          CompletionKind
	Detail        string
	Documentation string
	InsertText    string
	FilterText    string
	IsSnippet     bool
}

type wireCompletionList struct {
	Items []wireCompletionItem `json:"items"`
}

type wireCompletionItem struct {
	Label            string          `json:"label"`
	Kind             CompletionKind  `json:"kind"`
	Detail           string          `json:"detail"`
	Documentation    json.RawMessage `json:"documentation"`
	InsertText       string          `json:"insertText"`
	InsertTextFormat int             `json:"insertTextFormat"`
	FilterText       string          `json:"filterText"`
	TextEdit         *struct {
		NewText string `json:"newText"`
	} `json:"textEdit"`
}

const (
	insertFormatSnippet = 2
	maxCompletionItems  = 120
)

// Completion asks the server for completions at position of document.
func (c *Client) Completion(ctx context.Context, document Document, position Position) ([]CompletionItem, error) {
	const method = "textDocument/completion"
	if !c.capabilities.Completion {
		return nil, fmt.Errorf("%s: %w", method, ErrUnsupported)
	}
	if err := c.sync(document); err != nil {
		return nil, err
	}
	result, err := c.call(ctx, method, positionParams(document, position))
	if err != nil {
		return nil, err
	}
	return parseCompletions(result)
}

func parseCompletions(result json.RawMessage) ([]CompletionItem, error) {
	trimmed := bytes.TrimSpace(result)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var wireItems []wireCompletionItem
	if trimmed[0] == '{' {
		var list wireCompletionList
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, fmt.Errorf("read completions: %w", err)
		}
		wireItems = list.Items
	} else if err := json.Unmarshal(trimmed, &wireItems); err != nil {
		return nil, fmt.Errorf("read completions: %w", err)
	}
	limit := min(len(wireItems), maxCompletionItems)
	items := make([]CompletionItem, 0, limit)
	for _, w := range wireItems[:limit] {
		if w.Label == "" {
			continue
		}
		insert := w.InsertText
		if w.TextEdit != nil && w.TextEdit.NewText != "" {
			insert = w.TextEdit.NewText
		}
		items = append(items, CompletionItem{
			Label:         w.Label,
			Kind:          w.Kind,
			Detail:        strings.TrimSpace(w.Detail),
			Documentation: parseCompletionDoc(w.Documentation),
			InsertText:    insert,
			FilterText:    w.FilterText,
			IsSnippet:     w.InsertTextFormat == insertFormatSnippet,
		})
	}
	return items, nil
}

func parseCompletionDoc(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var plain string
	if json.Unmarshal(trimmed, &plain) == nil {
		return strings.TrimSpace(plain)
	}
	var markup struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(trimmed, &markup) == nil {
		return strings.TrimSpace(markup.Value)
	}
	return ""
}
