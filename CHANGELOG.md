# Changelog

## 0.2.1

- Added native zero-webview in-app auto-updater powered by MyGo (`plugins/updater/native`) with Ed25519 signature verification and binary delta updates via GitHub Releases.
- Added **Check for Updates…** to the `Perch` application menu and a dedicated **Updates** page in Settings with automatic check and background download toggles, plus a subtle update indicator badge when a newer release is available.

## 0.2.0

- Native macOS Liquid Glass UI with live-switchable Glass, Sidebar, and Solid materials, SF Symbols, unified 32px controls, elastic tabs with overflow menu, and live `.git/HEAD` branch pill.
- Terminal-grade floating island split panes (`⌘D` right / `⌘⇧D` down) with autonomous per-pane tab strips, Quick Open on new splits, shared file buffers, directional focus (`⌘⌥←/→/↑/↓`), Zoom (`⌘⇧↩`), proportional Equalize (`⌘⇧=`), cascade `⌘W`, and drag-to-split.
- Built-in LSP diagnostics and completion (`⌃Space` and typing) with lazy server startup and idle shutdown.
- Markdown 3-mode (Preview / dual-island Split / Source), Table of Contents jump, and caret whole-word highlighting.
- Compact directory tree and Hide Reviewed filter in Git Changes, diff layout toggle, project search path filters, linked Git worktree switcher, and macOS Dock drag-and-drop open.
