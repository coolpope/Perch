# Changelog

## 0.2.3

- Replaced the legacy external update dialog with a native inline software update experience inside **Settings → Updates** (live status card, Markdown release notes, download progress bar, one-click restart to update, automatic check/download preferences, and a built-in `perch` CLI PATH toggle).
- Redesigned the Settings center into 5 balanced pages (**Appearance**, **Editor & Reading** with a live Go typography preview, **Language Servers**, **Shortcuts**, and **Updates**) with clean three-layer tonal depth, unified pill controls, and aligned icon-first navigation.
- Introduced Perch's new obsidian Liquid Glass `P` flagship app icon (`resources/icon.png`), embedded Retina UI icon, matching geometric monochrome brand mark, and a new default **Perch** theme (Obsidian & Sapphire in Dark, Optical Crystal & Sapphire in Light) alongside **Paper** and **Warm**.
- Updated `README.md`, `README.zh-CN.md`, and all light/dark repository screenshots to showcase the latest interface and shortcuts.

## 0.2.2

- Added `perch` CLI support for opening folders, files, and exact `file:line[:col]` locations (`perch .`, `perch path/to/file:120:5`, multiple arguments, `-g`/`--goto`, `--`, `--cwd`, `-h`/`--help`, `-v`/`--version`), with UTF-8 column conversion, symlink-aware deepest-window matching, automatic Git repository root discovery (including worktrees and submodules), and async session-restore protection.
- Added **Perch → Install 'perch' Command in PATH** / **Uninstall 'perch' Command from PATH** menu actions on macOS, Linux, and Windows, installing a non-blocking launcher script without overwriting third-party binaries.
- Unified macOS Dock/Finder drag-and-drop routing with the same smart project-root discovery, symlink matching, and empty-window reuse while preserving literal filenames containing colons.

## 0.2.1

- Added native zero-webview in-app auto-updater powered by MyGo (`plugins/updater/native`) with Ed25519 signature verification and binary delta updates via GitHub Releases.
- Added **Check for Updates…** to the `Perch` application menu and a dedicated **Updates** page in Settings with automatic check and background download toggles, plus a subtle update indicator badge when a newer release is available.

## 0.2.0

- Native macOS Liquid Glass UI with live-switchable Glass, Sidebar, and Solid materials, SF Symbols, unified 32px controls, elastic tabs with overflow menu, and live `.git/HEAD` branch pill.
- Terminal-grade floating island split panes (`⌘D` right / `⌘⇧D` down) with autonomous per-pane tab strips, Quick Open on new splits, shared file buffers, directional focus (`⌘⌥←/→/↑/↓`), Zoom (`⌘⇧↩`), proportional Equalize (`⌘⇧=`), cascade `⌘W`, and drag-to-split.
- Built-in LSP diagnostics and completion (`⌃Space` and typing) with lazy server startup and idle shutdown.
- Markdown 3-mode (Preview / dual-island Split / Source), Table of Contents jump, and caret whole-word highlighting.
- Compact directory tree and Hide Reviewed filter in Git Changes, diff layout toggle, project search path filters, linked Git worktree switcher, and macOS Dock drag-and-drop open.
