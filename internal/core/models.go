package core

import (
	crand "crypto/rand"
	"fmt"
	"time"
)

// Folder represents a folder in the template hierarchy.
type Folder struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	ParentID           *string `json:"parent_id"` // can be null
	Enabled            bool    `json:"enabled"`
	SortOrder          int     `json:"sort_order"`
	TriggerKey         string  `json:"trigger_key,omitempty"`
	CollapsedByDefault bool    `json:"collapsed_by_default,omitempty"`
}

// Note represents a user note with optional images and search tags.
type Note struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	Tags      []string `json:"tags"`
	Images    []string `json:"images"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// Option represents a choice in a radio block.
type Option struct {
	Label  string `json:"label"`
	Output string `json:"output"`
}

// ShowIf defines conditional visibility for a block.
type ShowIf struct {
	FieldID  string   `json:"field_id,omitempty"`
	Operator string   `json:"operator,omitempty"` // "", "eq", "gt", "lt", "gte", "lte", "range"
	Equals   any      `json:"equals,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Visgroup string   `json:"visgroup,omitempty"`
}

// Block represents a single input or display component inside a Template.
type Block struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"` // "text", "input", "radio", "date", "calc", "matrix_checkbox", "matrix_radio"
	Label          string   `json:"label,omitempty"`
	Content        string   `json:"content,omitempty"`
	Default        any      `json:"default,omitempty"`
	Required       bool     `json:"required,omitempty"`
	Prefix         string   `json:"prefix,omitempty"`
	Suffix         string   `json:"suffix,omitempty"`
	Emit           *bool    `json:"emit,omitempty"`
	InputType      string   `json:"input_type,omitempty"`
	Format         string   `json:"format,omitempty"`
	AutoTimeFormat bool     `json:"auto_time_format,omitempty"`
	Options        []Option `json:"options,omitempty"`

	// Matrix properties
	Rows         []string `json:"rows,omitempty"`
	Cols         []string `json:"cols,omitempty"`
	Vals         any      `json:"vals,omitempty"` // map[string]map[string]string or map[string]string or [][]string
	RowEmptyVals any      `json:"row_empty_vals,omitempty"` // map[string]string or string
	Enum         string   `json:"enum,omitempty"`
	LastEnum     string   `json:"last_enum,omitempty"`
	RowEnum      string   `json:"row_enum,omitempty"`
	RowFormat    *string  `json:"row_format,omitempty"`

	// Calc properties
	Formula    string      `json:"formula,omitempty"`
	Preset     *string     `json:"preset,omitempty"`
	Precision  int         `json:"precision,omitempty"`
	Unit       string      `json:"unit,omitempty"`
	HideInputs bool        `json:"hide_inputs,omitempty"`
	GradeRules []GradeRule `json:"grade_rules,omitempty"`

	// Conditional rule
	ShowIf *ShowIf `json:"show_if,omitempty"`
}

// GradeRule maps a numeric score range [Min, Max] to a clinical grade/conclusion text.
type GradeRule struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Text string  `json:"text"`
}

// CalcPreset represents a user-saved custom calculator preset.
type CalcPreset struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	Formula   string `json:"formula"`
	Precision int    `json:"precision"`
	Unit      string `json:"unit"`
	Prefix    string `json:"prefix"`
	Suffix    string `json:"suffix"`
	Format    string `json:"format"`
}

// ScaleCriterionOption represents a single selectable option inside a scale criterion.
type ScaleCriterionOption struct {
	Label  string  `json:"label"`
	Score  float64 `json:"score"`
	Output string  `json:"output"`
}

// ScaleCriterion represents a clinical criterion inside a scale.
type ScaleCriterion struct {
	ID      string                 `json:"id"`
	Label   string                 `json:"label"`
	Options []ScaleCriterionOption `json:"options"`
}

// ScalePreset represents a clinical scale preset (criteria-based or classic radio options).
type ScalePreset struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	FullName    string           `json:"full_name"`
	Badge       string           `json:"badge"`
	Description string           `json:"description"`
	Label       string           `json:"label"`
	Prefix      string           `json:"prefix"`
	Criteria    []ScaleCriterion `json:"criteria,omitempty"`
	GradeRules  []GradeRule      `json:"grade_rules,omitempty"`
	Options     []Option         `json:"options,omitempty"`
}

// GetRowFormat returns the row format string or empty if nil.
func (b *Block) GetRowFormat() string {
	if b.RowFormat != nil {
		return *b.RowFormat
	}
	return ""
}

// SetRowFormat sets the row format pointer.
func (b *Block) SetRowFormat(s string) {
	b.RowFormat = &s
}

// GetPreset returns the preset string or empty if nil.
func (b *Block) GetPreset() string {
	if b.Preset != nil {
		return *b.Preset
	}
	return ""
}

// SetPreset sets the preset pointer.
func (b *Block) SetPreset(s string) {
	b.Preset = &s
}

// Template represents a document template containing sequential blocks.
type Template struct {
	ID         string  `json:"id"`
	FileName   string  `json:"file_name,omitempty"`
	Title      string  `json:"title"`
	FolderID   *string `json:"folder_id"` // can be null
	Trigger    string  `json:"trigger"`
	TriggerKey string  `json:"trigger_key,omitempty"` // "", "default", "instant", "space", "tab", "enter", or custom char
	Blocks     []Block `json:"blocks"`
	UpdatedAt  string  `json:"updated_at,omitempty"`
}

// WindowGeometry defines window bounds for settings.
type WindowGeometry struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Settings represents application settings.
type Settings struct {
	Theme                 string          `json:"theme"`
	FontSize              int             `json:"font_size"`
	HotkeyToggle          string          `json:"hotkey_toggle"`
	HotkeySearch          string          `json:"hotkey_search"`
	HotkeyCapture         string          `json:"hotkey_capture"`
	HotkeyFolders         string          `json:"hotkey_folders"`
	BackupEnabled         bool            `json:"backup_enabled"`
	BackupKeepDays        int             `json:"backup_keep_days"`
	DisableTelemetryTips  bool            `json:"disable_telemetry_tips"`
	CloseAfterInsert      bool            `json:"close_after_insert"`
	InstantMode           bool            `json:"instant_mode"`
	DefaultPasteDelayMs   int             `json:"paste_delay_ms"`
	DefaultRestoreDelayMs int             `json:"restore_delay_ms"`
	Delimiters            []string        `json:"delimiters"`
	FormPreviewMode       string          `json:"form_preview_mode"`
	FormPreviewWidth      int             `json:"form_preview_width"`
	FormPreviewHeight     int             `json:"form_preview_height"`
	WindowMainGeometry    *WindowGeometry `json:"window_main_geometry"`
	WindowTriggerGeometry *WindowGeometry `json:"window_trigger_geometry"`
}

// DefaultSettings returns settings initialized with standard defaults.
func DefaultSettings() Settings {
	return Settings{
		Theme:                 "classic-dark",
		FontSize:              14,
		HotkeyToggle:          "Ctrl+Space",
		HotkeySearch:          "Alt+Space",
		HotkeyCapture:         "Ctrl+Alt+S",
		HotkeyFolders:         "Ctrl+Alt+F",
		BackupEnabled:         true,
		BackupKeepDays:        7,
		CloseAfterInsert:      true,
		InstantMode:           false,
		DefaultPasteDelayMs:   15,
		DefaultRestoreDelayMs: 120,
		Delimiters:            []string{" ", "\t", "\n"},
		FormPreviewMode:       "right",
		FormPreviewWidth:      420,
		FormPreviewHeight:     240,
	}
}

// Stats represents template usage statistics.
type Stats struct {
	TotalInserts   int            `json:"total_inserts"`
	TemplatesUsage map[string]int `json:"templates_usage"`
	DailyUsage     map[string]int `json:"daily_usage"`
}

// DefaultStats returns an empty initialized Stats structure.
func DefaultStats() Stats {
	return Stats{
		TotalInserts:   0,
		TemplatesUsage: make(map[string]int),
		DailyUsage:     make(map[string]int),
	}
}

// GenerateUUID generates a random UUID v4 string.
func GenerateUUID() string {
	var b [16]byte
	_, _ = crand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// StringPtr returns a pointer to the given string.
func StringPtr(s string) *string {
	return &s
}

// BoolPtr returns a pointer to the given bool.
func BoolPtr(b bool) *bool {
	return &b
}

// NowISO returns current time in ISO 8601 format.
func NowISO() string {
	return time.Now().Format("2006-01-02T15:04:05.000000")
}
