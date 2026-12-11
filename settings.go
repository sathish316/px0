package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// px0 keeps no state inside a workspace. The user's preferences and choices
// are stored with the other per-user files px0 writes (~/.px0/settings.json),
// never in the working tree.

// settings stores user configuration written to ~/.px0/settings.json (or XDG_CONFIG_HOME/px0/settings.json).
// All settings are optional pointers so omitted values fall back to application defaults.
type settings struct {
	Agent  string            `json:"agent,omitempty"`
	Models map[string]string `json:"models,omitempty"`

	EditorFontSize              *float64 `json:"editor.fontSize,omitempty"`
	EditorFontFamily            *string  `json:"editor.fontFamily,omitempty"`
	EditorLineHeight            *float64 `json:"editor.lineHeight,omitempty"`
	EditorTabSize               *int     `json:"editor.tabSize,omitempty"`
	EditorWordWrap              *string  `json:"editor.wordWrap,omitempty"`
	EditorLineNumbers           *string  `json:"editor.lineNumbers,omitempty"`
	EditorVimMode               *bool    `json:"editor.vimMode,omitempty"`
	EditorRenderWhitespace      *string  `json:"editor.renderWhitespace,omitempty"`
	EditorMinimapEnabled        *bool    `json:"editor.minimap.enabled,omitempty"`
	WorkbenchColorTheme         *string  `json:"workbench.colorTheme,omitempty"`
	DiffEditorRenderSideBySide  *bool    `json:"diffEditor.renderSideBySide,omitempty"`
	MarkdownPreviewOpen         *bool    `json:"markdown.preview.open,omitempty"`
	TablePreviewOpen            *bool    `json:"table.preview.open,omitempty"`
	TelemetryEnabled            *bool    `json:"telemetry.enabled,omitempty"`
	GitHubToken                 *string  `json:"github.token,omitempty"`
	GitCommitMessageInstruction *string  `json:"git.commitMessageInstruction,omitempty"`
	ServerBasePath              *string  `json:"server.basePath,omitempty"`
	ExplorerAutoReveal          *bool    `json:"explorer.autoReveal,omitempty"`

	CodeGrokEnabled        *bool `json:"codegrok.enabled,omitempty"`
	CodeGrokInline         *bool `json:"codegrok.inline.enabled,omitempty"`
	CodeGrokPRGrok         *bool `json:"codegrok.prgrok.enabled,omitempty"`
	CodeGrokCommitGrok     *bool `json:"codegrok.commitgrok.enabled,omitempty"`
	CodeGrokCodeWiki       *bool `json:"codegrok.codewiki.enabled,omitempty"`
	CodeGrokVisualizations *bool `json:"codegrok.visualizations.enabled,omitempty"`
	CodeGrokAgentReview    *bool `json:"codegrok.agentreview.enabled,omitempty"`
	CodeGrokRefactor       *bool `json:"codegrok.refactor.enabled,omitempty"`
	CodeGrokSmells         *bool `json:"codegrok.smells.enabled,omitempty"`
	CodeGrokVisualDiagrams *bool `json:"codegrok.visualDiagrams.enabled,omitempty"`
	CodeGrokNarration      *bool `json:"codegrok.narration.enabled,omitempty"`
	CodeGrokQueueThread    *bool `json:"codegrok.queueThread.enabled,omitempty"`
}

const (
	SettingCodeGrokEnabled        = "codegrok.enabled"
	SettingCodeGrokInline         = "codegrok.inline.enabled"
	SettingCodeGrokPRGrok         = "codegrok.prgrok.enabled"
	SettingCodeGrokCommitGrok     = "codegrok.commitgrok.enabled"
	SettingCodeGrokCodeWiki       = "codegrok.codewiki.enabled"
	SettingCodeGrokVisualizations = "codegrok.visualizations.enabled"
	SettingCodeGrokAgentReview    = "codegrok.agentreview.enabled"
	SettingCodeGrokRefactor       = "codegrok.refactor.enabled"
	SettingCodeGrokSmells         = "codegrok.smells.enabled"
	SettingCodeGrokVisualDiagrams = "codegrok.visualDiagrams.enabled"
	SettingCodeGrokNarration      = "codegrok.narration.enabled"
	SettingCodeGrokQueueThread    = "codegrok.queueThread.enabled"
)

var settingsMu sync.Mutex

// settingsPath mirrors stateFilePath in update.go: honour the XDG location when
// it is set, otherwise fall back to ~/.px0.
func settingsPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "px0", "settings.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".px0", "settings.json")
}

// settingSchemaItem describes a configurable setting for dynamic rendering in the settings modal.
type settingSchemaItem struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Type        string   `json:"type"` // "string", "number", "boolean", "select"
	Default     any      `json:"default"`
	Options     []string `json:"options,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Step        *float64 `json:"step,omitempty"`
	Secret      bool     `json:"secret,omitempty"` // render as a masked input; still returned in plaintext by /api/settings, same trust model as every other local setting
}

func numPtr(v float64) *float64 { return &v }

var settingsSchema = []settingSchemaItem{
	{
		Key:         "editor.fontSize",
		Title:       "Font Size",
		Description: "Controls the font size in pixels for the code viewer.",
		Category:    "Text Editor",
		Type:        "number",
		Default:     13.5,
		Min:         numPtr(9.0),
		Max:         numPtr(32.0),
		Step:        numPtr(0.5),
	},
	{
		Key:         "editor.fontFamily",
		Title:       "Font Family",
		Description: "Controls the font family used in the code viewer.",
		Category:    "Text Editor",
		Type:        "string",
		Default:     `"JetBrains Mono", "Fira Code", "Cascadia Code", "SF Mono", Menlo, Consolas, ui-monospace, monospace`,
	},
	{
		Key:         "editor.lineHeight",
		Title:       "Line Height",
		Description: "Controls the line height in pixels for the code viewer.",
		Category:    "Text Editor",
		Type:        "number",
		Default:     21.0,
		Min:         numPtr(14.0),
		Max:         numPtr(48.0),
		Step:        numPtr(1.0),
	},
	{
		Key:         "editor.tabSize",
		Title:       "Tab Size",
		Description: "The number of spaces a tab is equal to.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     4,
		Options:     []string{"2", "4", "8"},
	},
	{
		Key:         "editor.wordWrap",
		Title:       "Word Wrap",
		Description: "Controls whether lines should wrap around or scroll horizontally.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "on",
		Options:     []string{"on", "off"},
	},
	{
		Key:         "editor.lineNumbers",
		Title:       "Line Numbers",
		Description: "Controls the display of line numbers in the gutter.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "on",
		Options:     []string{"on", "off"},
	},
	{
		Key:         "editor.vimMode",
		Title:       "Vim Keybindings",
		Description: "Enable Vim modal navigation (Normal mode, Visual mode, motions, search, and LSP shortcuts).",
		Category:    "Text Editor",
		Type:        "boolean",
		Default:     false,
	},
	{
		Key:         "editor.renderWhitespace",
		Title:       "Render Whitespace",
		Description: "Controls how whitespace characters are rendered in the viewer.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "selection",
		Options:     []string{"none", "boundary", "selection", "all"},
	},
	{
		Key:         "editor.minimap.enabled",
		Title:       "Minimap Hits",
		Description: "Controls whether search hit indicators are shown in the scroll minimap gutter.",
		Category:    "Text Editor",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "workbench.colorTheme",
		Title:       "Color Theme",
		Description: "Specifies the color theme used in the workbench.",
		Category:    "Workbench",
		Type:        "select",
		Default:     "catppuccin-mocha",
		Options: []string{
			"catppuccin-mocha", "catppuccin-latte",
			"github-dark", "dark", "light",
			"dracula", "gruvbox-dark", "gruvbox-light",
			"monokai", "nord", "one-dark", "rose-pine",
			"solarized-dark", "solarized-light",
		},
	},
	{
		Key:         "diffEditor.renderSideBySide",
		Title:       "Diff Side By Side",
		Description: "Controls whether the diff editor shows changes in split (side-by-side) or unified mode.",
		Category:    "Workbench",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "markdown.preview.open",
		Title:       "Markdown Preview",
		Description: "Controls whether Markdown files open in rendered preview by default.",
		Category:    "Workbench",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "table.preview.open",
		Title:       "Table View",
		Description: "Controls whether CSV and TSV files open as a table by default.",
		Category:    "Workbench",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "editor.cursorStyle",
		Title:       "Cursor Style",
		Description: "Controls the cursor style in the code viewer.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "line",
		Options:     []string{"line", "block", "underline"},
	},
	{
		Key:         "editor.cursorBlinking",
		Title:       "Cursor Blinking",
		Description: "Controls the cursor animation style.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "smooth",
		Options:     []string{"blink", "smooth", "solid"},
	},
	{
		Key:         "editor.renderLineHighlight",
		Title:       "Render Line Highlight",
		Description: "Controls how the editor should render the current line highlight.",
		Category:    "Text Editor",
		Type:        "select",
		Default:     "line",
		Options:     []string{"line", "none"},
	},
	{
		Key:         "editor.occurrencesHighlight",
		Title:       "Occurrences Highlight",
		Description: "Controls whether the editor should highlight occurrences of the selected word.",
		Category:    "Text Editor",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "editor.scrollBeyondLastLine",
		Title:       "Scroll Beyond Last Line",
		Description: "Controls whether the editor will scroll beyond the last line of the file.",
		Category:    "Text Editor",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "editor.bracketPairColorization",
		Title:       "Bracket Pair Colorization",
		Description: "Controls whether bracket pair colorization and matching is enabled.",
		Category:    "Text Editor",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "explorer.compactFolders",
		Title:       "Compact Folders",
		Description: "Controls whether the file tree renders single-child directory chains compactly.",
		Category:    "Files & Explorer",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "explorer.autoReveal",
		Title:       "Auto Reveal",
		Description: "Controls whether the file explorer automatically scrolls to and reveals active tabs.",
		Category:    "Files & Explorer",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "files.exclude",
		Title:       "Files Exclude Patterns",
		Description: "Configure glob patterns for excluding files and folders from search and trees.",
		Category:    "Files & Explorer",
		Type:        "string",
		Default:     "**/.git, **/node_modules, **/target, **/.DS_Store",
	},
	{
		Key:         "search.smartCase",
		Title:       "Smart Case Search",
		Description: "Searches case-insensitively when query is lowercase, and case-sensitively when uppercase characters exist.",
		Category:    "Search",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "search.maxResults",
		Title:       "Max Search Results",
		Description: "Controls the maximum number of results returned in workspace-wide searches.",
		Category:    "Search",
		Type:        "number",
		Default:     1000.0,
		Min:         numPtr(50.0),
		Max:         numPtr(10000.0),
		Step:        numPtr(50.0),
	},
	{
		Key:         "diffEditor.ignoreTrimWhitespace",
		Title:       "Diff: Ignore Trim Whitespace",
		Description: "Controls whether the diff viewer ignores changes in leading or trailing whitespace.",
		Category:    "Git & Diff",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "git.gutterIndicators",
		Title:       "Git Gutter Indicators",
		Description: "Controls whether changed line indicators are shown in the editor gutter.",
		Category:    "Git & Diff",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "lsp.enabled",
		Title:       "Language Server Protocol (LSP)",
		Description: "Master switch for language server integrations (definitions, references, diagnostics).",
		Category:    "LSP & Intelligence",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "lsp.hover.enabled",
		Title:       "Hover Documentation",
		Description: "Controls whether hovercards with documentation and type signatures appear on hover.",
		Category:    "LSP & Intelligence",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "agent.harness",
		Title:       "Coding Harness",
		Description: "Coding agent harness invoked for code edits (e.g. claude, gemini, cursor-agent, agy, opencode, codex, aider, goose).",
		Category:    "Agent / AI",
		Type:        "string",
		Default:     "",
	},
	{
		Key:         "agent.timeoutSeconds",
		Title:       "Agent Timeout (Seconds)",
		Description: "Controls the maximum execution time in seconds for agent edits before canceling.",
		Category:    "Agent / AI",
		Type:        "number",
		Default:     120.0,
		Min:         numPtr(10.0),
		Max:         numPtr(600.0),
		Step:        numPtr(10.0),
	},
	{
		Key:         "agent.autoAcceptEdits",
		Title:       "Auto Accept Agent Edits",
		Description: "Controls whether agent-generated code diffs are accepted without manual confirmation.",
		Category:    "Agent / AI",
		Type:        "boolean",
		Default:     false,
	},
	{
		Key:         SettingCodeGrokEnabled,
		Title:       "CodeGrok Features (Master Switch)",
		Description: "Master switch for all CodeGrok and code understanding features. Turning this off hides every feature below without resetting your individual toggles.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokInline,
		Title:       "CodeGrok (Inline File Explanation)",
		Description: "Show the CodeGrok button in the sidebar footer to explain the open file inline, element by element, inside the editor.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokPRGrok,
		Title:       "PRGrok (Pull Request Explanation)",
		Description: "Show the PRGrok button in the sidebar footer to browse GitHub or Bitbucket pull requests and explain diffs hunk by hunk.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokCommitGrok,
		Title:       "CommitGrok (Commit History Explanation)",
		Description: "Show the CommitGrok button in the sidebar footer to browse local git commit history with a merge graph and explain commits.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokCodeWiki,
		Title:       "CodeWiki (Project Wiki Generator)",
		Description: "Show the CodeWiki button in the sidebar footer to draft an agent thread that generates a navigable Markdown wiki in .codewiki/.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokVisualizations,
		Title:       "Visualizations (CodeCity 3D)",
		Description: "Show the Visualizations button in the sidebar footer to open interactive repository visualizations such as 3D CodeCity.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokAgentReview,
		Title:       "AgentReview (AI PR Review)",
		Description: "Show the AgentReview button in the sidebar footer to draft, curate, and publish GitHub pull request reviews with an agent.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokRefactor,
		Title:       "Refactor Catalog",
		Description: "Show the Refactor tab in the right inspector for catalog-driven refactoring strategies that draft an agent thread.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokSmells,
		Title:       "Code Smells",
		Description: "Show the Smells tab in the right inspector to detect code smells (STATIC, LSP, and LLM detectors) and send findings to an agent thread.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokVisualDiagrams,
		Title:       "Visual Explanations (Mermaid Diagrams)",
		Description: "Show the Explain visually button in PRGrok, CommitGrok, and CodeGrok to generate Mermaid diagrams alongside explanations.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokNarration,
		Title:       "Voice Narration (Kokoro TTS)",
		Description: "Show the Narrate button, voice controls, and speak pills in PRGrok, CommitGrok, and CodeGrok for spoken walkthroughs.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         SettingCodeGrokQueueThread,
		Title:       "Queue Agent Thread",
		Description: "Enable queueing multiple file and line commands (Alt+Q, selection bar, and context menu) to send together in a single agent thread turn.",
		Category:    "CodeGrok",
		Type:        "boolean",
		Default:     true,
	},
	{
		Key:         "git.commitMessageInstruction",
		Title:       "Commit Message Instructions",
		Description: "Extra instructions given to the coding harness when it writes a commit message for the staged diff (e.g. \"Follow Conventional Commits\" or \"Reference the ticket number in the branch name\").",
		Category:    "Git & Diff",
		Type:        "textarea",
		Default:     "",
	},
	{
		Key:         "github.token",
		Title:       "GitHub Token",
		Description: "Personal access token used to check out and review pull requests (px0 <url>). Takes precedence over the GITHUB_TOKEN environment variable and 'gh auth token'.",
		Category:    "GitHub",
		Type:        "string",
		Default:     "",
		Secret:      true,
	},
	{
		Key:         "server.basePath",
		Title:       "Base Path",
		Description: "Base URL path prefix for the px0 server and web interface (e.g. /rev-123/).",
		Category:    "Server",
		Type:        "string",
		Default:     "/",
	},
}

func settingBool(m map[string]any, key string, def bool) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch b := v.(type) {
	case bool:
		return b
	case string:
		if b == "true" {
			return true
		}
		if b == "false" {
			return false
		}
	}
	return def
}

// codeGrokFeatureEnabled reports whether a CodeGrok or code-understanding
// feature is enabled in settings. Both the master switch (codegrok.enabled)
// and each individual toggle default to true when unset.
func codeGrokFeatureEnabled(key string) bool {
	m := readMergedSettingsMap()
	if !settingBool(m, SettingCodeGrokEnabled, true) {
		return false
	}
	if key == "" || key == SettingCodeGrokEnabled {
		return true
	}
	return settingBool(m, key, true)
}

func defaultSettingsMap() map[string]any {
	res := make(map[string]any, len(settingsSchema)+3)
	for _, item := range settingsSchema {
		res[item.Key] = item.Default
	}
	res["explorer.autoRelveal"] = true
	res["agent"] = ""
	res["models"] = map[string]string{}
	return res
}

// readSettingsRawMap returns the raw JSON contents unmarshaled into a map.
// It never fails: a missing or corrupt file returns an empty map.
func readSettingsRawMap() map[string]any {
	p := settingsPath()
	if p == "" {
		return map[string]any{}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// readSettings never fails: a missing or corrupt file simply means no choice
// has been made yet, which is the same as a fresh install.
func readSettings() settings {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return readSettingsLocked()
}

func readSettingsLocked() settings {
	var s settings
	raw := readSettingsRawMap()
	if len(raw) == 0 {
		return s
	}

	// Unmarshal known typed fields
	if b, err := json.Marshal(raw); err == nil {
		_ = json.Unmarshal(b, &s)
	}

	// Bi-directional bridge between agent <-> agent.harness
	if s.Agent == "" {
		if h, ok := raw["agent.harness"].(string); ok && h != "" {
			s.Agent = h
		}
	}
	// Support server.basePath and basePath fallback
	if s.ServerBasePath == nil {
		if bp, ok := raw["server.basePath"].(string); ok && bp != "" {
			s.ServerBasePath = &bp
		} else if bp, ok := raw["basePath"].(string); ok && bp != "" {
			s.ServerBasePath = &bp
		}
	}
	// Bi-directional bridge between models <-> agent.models
	if s.Models == nil || len(s.Models) == 0 {
		if am, ok := raw["agent.models"].(map[string]any); ok {
			s.Models = make(map[string]string, len(am))
			for k, v := range am {
				if vs, ok := v.(string); ok {
					s.Models[k] = vs
				}
			}
		}
	}
	// Support explorer.autoReveal and explorer.autoRelveal
	if s.ExplorerAutoReveal == nil {
		if ar, ok := raw["explorer.autoReveal"].(bool); ok {
			s.ExplorerAutoReveal = &ar
		} else if ar, ok := raw["explorer.autoRelveal"].(bool); ok {
			s.ExplorerAutoReveal = &ar
		} else if ar, ok := raw["autoReveal"].(bool); ok {
			s.ExplorerAutoReveal = &ar
		} else if ar, ok := raw["autoRelveal"].(bool); ok {
			s.ExplorerAutoReveal = &ar
		}
	}

	return s
}

// readMergedSettingsMap returns all settings, overlaying stored settings onto defaults.
func readMergedSettingsMap() map[string]any {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	res := defaultSettingsMap()
	raw := readSettingsRawMap()

	for k, v := range raw {
		res[k] = v
	}

	// Synchronize agent / agent.harness
	if ag, ok := raw["agent"].(string); ok && ag != "" {
		res["agent.harness"] = ag
	} else if ah, ok := raw["agent.harness"].(string); ok && ah != "" {
		res["agent"] = ah
	}

	// Synchronize models / agent.models
	if m, ok := raw["models"].(map[string]any); ok && len(m) > 0 {
		res["agent.models"] = m
	} else if am, ok := raw["agent.models"].(map[string]any); ok && len(am) > 0 {
		res["models"] = am
	}

	// Synchronize server.basePath / basePath
	if bp, ok := raw["server.basePath"].(string); ok && bp != "" {
		res["server.basePath"] = bp
	} else if bp, ok := raw["basePath"].(string); ok && bp != "" {
		res["server.basePath"] = bp
	}

	// Synchronize explorer.autoReveal / explorer.autoRelveal
	if ar, ok := raw["explorer.autoReveal"].(bool); ok {
		res["explorer.autoReveal"] = ar
		res["explorer.autoRelveal"] = ar
	} else if ar, ok := raw["explorer.autoRelveal"].(bool); ok {
		res["explorer.autoReveal"] = ar
		res["explorer.autoRelveal"] = ar
	} else if ar, ok := raw["autoReveal"].(bool); ok {
		res["explorer.autoReveal"] = ar
		res["explorer.autoRelveal"] = ar
	} else if ar, ok := raw["autoRelveal"].(bool); ok {
		res["explorer.autoReveal"] = ar
		res["explorer.autoRelveal"] = ar
	} else {
		res["explorer.autoReveal"] = true
		res["explorer.autoRelveal"] = true
	}

	return res
}

// readRawSettingsJSON returns formatted settings.json file content as string.
func readRawSettingsJSON() string {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	p := settingsPath()
	if p == "" {
		return "{}\n"
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		return "{\n}\n"
	}
	// Pretty format if possible
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err == nil {
		if formatted, err := json.MarshalIndent(raw, "", "  "); err == nil {
			return string(formatted) + "\n"
		}
	}
	return string(data)
}

// writeSettings saves the agent and models choices while preserving other settings.
func writeSettings(s settings) error {
	p := settingsPath()
	if p == "" {
		return errors.New("no home directory to save settings in")
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()

	raw := readSettingsRawMap()
	if s.Agent != "" {
		raw["agent"] = s.Agent
		raw["agent.harness"] = s.Agent
	} else {
		delete(raw, "agent")
		delete(raw, "agent.harness")
	}

	if s.Models != nil && len(s.Models) > 0 {
		raw["models"] = s.Models
		raw["agent.models"] = s.Models
	} else if s.Agent == "" {
		delete(raw, "models")
		delete(raw, "agent.models")
	}

	return writeRawMapLocked(p, raw)
}

// updateSettingsMap merges key-value pairs into settings.json without losing existing keys.
func updateSettingsMap(updates map[string]any) error {
	p := settingsPath()
	if p == "" {
		return errors.New("no home directory to save settings in")
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()

	raw := readSettingsRawMap()
	for k, v := range updates {
		if v == nil {
			delete(raw, k)
		} else {
			raw[k] = v
		}

		// Keep agent / agent.harness in sync
		if k == "agent" {
			if v == nil || v == "" {
				delete(raw, "agent.harness")
			} else {
				raw["agent.harness"] = v
			}
		} else if k == "agent.harness" {
			if v == nil || v == "" {
				delete(raw, "agent")
			} else {
				raw["agent"] = v
			}
		}

		// Keep models / agent.models in sync
		if k == "models" {
			if v == nil {
				delete(raw, "agent.models")
			} else {
				raw["agent.models"] = v
			}
		} else if k == "agent.models" {
			if v == nil {
				delete(raw, "models")
			} else {
				raw["models"] = v
			}
		}

		// Keep server.basePath / basePath in sync
		if k == "server.basePath" {
			if v == nil || v == "" {
				delete(raw, "server.basePath")
				delete(raw, "basePath")
			} else {
				raw["server.basePath"] = v
			}
		} else if k == "basePath" {
			if v == nil || v == "" {
				delete(raw, "server.basePath")
				delete(raw, "basePath")
			} else {
				raw["server.basePath"] = v
				raw["basePath"] = v
			}
		}

		// Keep explorer.autoReveal / explorer.autoRelveal in sync
		if k == "explorer.autoReveal" || k == "explorer.autoRelveal" || k == "autoReveal" || k == "autoRelveal" {
			if v == nil {
				delete(raw, "explorer.autoReveal")
				delete(raw, "explorer.autoRelveal")
				delete(raw, "autoReveal")
				delete(raw, "autoRelveal")
			} else {
				raw["explorer.autoReveal"] = v
				raw["explorer.autoRelveal"] = v
			}
		}
	}

	return writeRawMapLocked(p, raw)
}

// saveRawSettingsJSON parses and validates raw JSON text and writes it formatted.
func saveRawSettingsJSON(rawJSON []byte) error {
	var m map[string]any
	if err := json.Unmarshal(rawJSON, &m); err != nil {
		return err
	}

	p := settingsPath()
	if p == "" {
		return errors.New("no home directory to save settings in")
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()

	// Sync agent bridges if present
	if ag, ok := m["agent"].(string); ok && ag != "" {
		m["agent.harness"] = ag
	} else if ah, ok := m["agent.harness"].(string); ok && ah != "" {
		m["agent"] = ah
	}

	return writeRawMapLocked(p, m)
}

func writeRawMapLocked(p string, raw map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), 0o644)
}
