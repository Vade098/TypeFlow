package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Storage handles persistent JSON file storage for folders, templates, settings, and stats.
type Storage struct {
	mu                sync.RWMutex
	backupMu          sync.Mutex
	cacheMu           sync.Mutex
	foldersCache      []Folder
	foldersLoaded     bool
	templatesCache    []Template
	templatesLoaded   bool
	BaseDir           string
	TemplatesDir      string
	TrashTemplatesDir string
	BackupsDir        string
	FoldersFile       string
	SettingsFile      string
	StatsFile         string
	CalcPresetsFile   string
	ScalePresetsFile  string
	NotesFile         string
	NotesImagesDir    string
}

// DefaultDataDir returns the "data" directory located next to the running executable.
func DefaultDataDir() string {
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		return filepath.Join(filepath.Dir(exePath), "data")
	}
	if abs, err := filepath.Abs("data"); err == nil {
		return abs
	}
	return "data"
}

// NewStorage initializes a new Storage instance with the given base directory.
func NewStorage(baseDir string) (*Storage, error) {
	resolved := baseDir
	if resolved == "" {
		resolved = DefaultDataDir()
	}
	absBase, err := filepath.Abs(resolved)
	if err != nil {
		absBase = resolved
	}

	s := &Storage{
		BaseDir:           absBase,
		TemplatesDir:      filepath.Join(absBase, "templates"),
		TrashTemplatesDir: filepath.Join(absBase, "trash", "templates"),
		BackupsDir:        filepath.Join(absBase, "backups"),
		FoldersFile:       filepath.Join(absBase, "folders.json"),
		SettingsFile:      filepath.Join(absBase, "settings.json"),
		StatsFile:         filepath.Join(absBase, "stats.json"),
		CalcPresetsFile:   filepath.Join(absBase, "calc_presets.json"),
		ScalePresetsFile:  filepath.Join(absBase, "scale_presets.json"),
		NotesFile:         filepath.Join(absBase, "notes.json"),
		NotesImagesDir:    filepath.Join(absBase, "notes_images"),
	}

	if err := os.MkdirAll(s.TemplatesDir, 0755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.TrashTemplatesDir, 0755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.BackupsDir, 0755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.NotesImagesDir, 0755); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *Storage) safeWriteJSON(path string, data any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := fmt.Sprintf("%s.tmp_%s", path, GenerateUUID()[:6])
	if err := os.WriteFile(tmpPath, bytes, 0644); err != nil {
		return err
	}

	// Retry loop for Windows file locking
	var renameErr error
	for attempt := 0; attempt < 5; attempt++ {
		renameErr = os.Rename(tmpPath, path)
		if renameErr == nil {
			return nil
		}
		time.Sleep(time.Duration(50*(attempt+1)) * time.Millisecond)
	}

	// Fallback direct write
	if err := os.WriteFile(path, bytes, 0644); err != nil {
		return err
	}
	_ = os.Remove(tmpPath)
	return nil
}

func cloneFolders(src []Folder) []Folder {
	if len(src) == 0 {
		return []Folder{}
	}
	out := make([]Folder, len(src))
	for i, f := range src {
		if f.ParentID != nil {
			p := *f.ParentID
			f.ParentID = &p
		}
		out[i] = f
	}
	return out
}

func cloneTemplate(t Template) Template {
	if t.FolderID != nil {
		f := *t.FolderID
		t.FolderID = &f
	}
	if len(t.Blocks) > 0 {
		blocks := make([]Block, len(t.Blocks))
		copy(blocks, t.Blocks)
		t.Blocks = blocks
	}
	return t
}

func cloneTemplates(src []Template) []Template {
	if len(src) == 0 {
		return []Template{}
	}
	out := make([]Template, len(src))
	for i, t := range src {
		out[i] = cloneTemplate(t)
	}
	return out
}

func (s *Storage) invalidateFoldersCache() {
	s.cacheMu.Lock()
	s.foldersLoaded = false
	s.foldersCache = nil
	s.cacheMu.Unlock()
}

func (s *Storage) invalidateTemplatesCache() {
	s.cacheMu.Lock()
	s.templatesLoaded = false
	s.templatesCache = nil
	s.cacheMu.Unlock()
}

// LoadFolders reads all folders from folders.json (using in-memory cache when populated).
func (s *Storage) LoadFolders() ([]Folder, error) {
	s.cacheMu.Lock()
	if s.foldersLoaded {
		cached := cloneFolders(s.foldersCache)
		s.cacheMu.Unlock()
		return cached, nil
	}
	s.cacheMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()

	var folders []Folder
	if _, err := os.Stat(s.FoldersFile); os.IsNotExist(err) {
		folders = []Folder{}
	} else {
		data, err := os.ReadFile(s.FoldersFile)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &folders); err != nil {
			folders = []Folder{}
		}
	}

	sort.Slice(folders, func(i, j int) bool {
		if folders[i].SortOrder != folders[j].SortOrder {
			return folders[i].SortOrder < folders[j].SortOrder
		}
		return folders[i].Name < folders[j].Name
	})

	s.cacheMu.Lock()
	s.foldersCache = cloneFolders(folders)
	s.foldersLoaded = true
	s.cacheMu.Unlock()

	return folders, nil
}

// SaveFolders writes folders list to folders.json.
func (s *Storage) SaveFolders(folders []Folder) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.safeWriteJSON(s.FoldersFile, folders); err != nil {
		return err
	}
	s.invalidateFoldersCache()
	return nil
}

// RenameFolder changes the name of a folder.
func (s *Storage) RenameFolder(folderID string, newName string) (*Folder, error) {
	folders, err := s.LoadFolders()
	if err != nil {
		return nil, err
	}

	var found *Folder
	for i := range folders {
		if folders[i].ID == folderID {
			folders[i].Name = strings.TrimSpace(newName)
			found = &folders[i]
			break
		}
	}

	if found == nil {
		return nil, fmt.Errorf("folder not found: %s", folderID)
	}

	if err := s.SaveFolders(folders); err != nil {
		return nil, err
	}
	return found, nil
}

// DeleteFolderAdvanced deletes a folder with options to cascade delete or reassign its templates.
func (s *Storage) DeleteFolderAdvanced(
	folderID string,
	deleteTemplates bool,
	moveToFolderID *string,
) error {
	folders, err := s.LoadFolders()
	if err != nil {
		return err
	}

	var target *Folder
	for i := range folders {
		if folders[i].ID == folderID {
			target = &folders[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("folder not found: %s", folderID)
	}

	// Handle templates belonging to this folder
	templates, err := s.LoadTemplates()
	if err != nil {
		return err
	}

	for _, tpl := range templates {
		if tpl.FolderID != nil && *tpl.FolderID == folderID {
			if deleteTemplates {
				_ = s.DeleteTemplate(tpl.ID, true)
			} else {
				tpl.FolderID = moveToFolderID
				_, _ = s.SaveTemplate(&tpl)
			}
		}
	}

	// Reparent child folders
	for i := range folders {
		if folders[i].ParentID != nil && *folders[i].ParentID == folderID {
			folders[i].ParentID = target.ParentID
		}
	}

	// Remove target folder
	var remaining []Folder
	for _, f := range folders {
		if f.ID != folderID {
			remaining = append(remaining, f)
		}
	}

	return s.SaveFolders(remaining)
}

// LoadTemplates reads all templates from data/templates/*.json (using in-memory cache when populated).
func (s *Storage) LoadTemplates() ([]Template, error) {
	s.cacheMu.Lock()
	if s.templatesLoaded {
		cached := cloneTemplates(s.templatesCache)
		s.cacheMu.Unlock()
		return cached, nil
	}
	s.cacheMu.Unlock()

	s.mu.RLock()
	defer s.mu.RUnlock()

	files, err := os.ReadDir(s.TemplatesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Template{}, nil
		}
		return nil, err
	}

	var templates []Template
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.TemplatesDir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var t Template
		if err := json.Unmarshal(data, &t); err == nil {
			t.FileName = strings.TrimSuffix(file.Name(), ".json")
			templates = append(templates, t)
		}
	}

	sort.Slice(templates, func(i, j int) bool {
		return strings.ToLower(templates[i].Title) < strings.ToLower(templates[j].Title)
	})

	s.cacheMu.Lock()
	s.templatesCache = cloneTemplates(templates)
	s.templatesLoaded = true
	s.cacheMu.Unlock()

	return templates, nil
}

// TransliterateFilename converts a template title (including Cyrillic) into a safe, lowercase ASCII filename stem.
func TransliterateFilename(title string) string {
	cyrillicMap := map[rune]string{
		'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d",
		'е': "e", 'ё': "yo", 'ж': "zh", 'з': "z", 'и': "i",
		'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n",
		'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t",
		'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch",
		'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "",
		'э': "e", 'ю': "yu", 'я': "ya",
	}

	lower := strings.ToLower(strings.TrimSpace(title))
	var b strings.Builder
	lastUnderscore := false

	appendUnderscore := func() {
		if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}

	for _, r := range lower {
		// Strip Windows-forbidden characters
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			continue
		}
		if tr, ok := cyrillicMap[r]; ok {
			if tr != "" {
				b.WriteString(tr)
				lastUnderscore = false
			}
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if r == '-' {
			b.WriteByte('-')
			lastUnderscore = false
		} else {
			appendUnderscore()
		}
	}

	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "template"
	}
	return res
}

// findTemplateFileLocked locates a template JSON file in dir by its internal ID.
func (s *Storage) findTemplateFileLocked(dir, templateID string) (string, *Template, error) {
	if templateID == "" {
		return "", nil, nil
	}

	// Fast path: <templateID>.json
	directPath := filepath.Join(dir, templateID+".json")
	if data, err := os.ReadFile(directPath); err == nil {
		var t Template
		if err := json.Unmarshal(data, &t); err == nil && t.ID == templateID {
			t.FileName = templateID
			return directPath, &t, nil
		}
	}

	files, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, nil
		}
		return "", nil, err
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var t Template
		if err := json.Unmarshal(data, &t); err == nil && t.ID == templateID {
			t.FileName = strings.TrimSuffix(file.Name(), ".json")
			return path, &t, nil
		}
	}

	return "", nil, nil
}

// uniqueTemplateFilenameLocked returns a collision-free filename stem for the given title.
func (s *Storage) uniqueTemplateFilenameLocked(title string, currentPath string) string {
	base := TransliterateFilename(title)
	candidate := base
	for i := 1; ; i++ {
		path := filepath.Join(s.TemplatesDir, candidate+".json")
		if currentPath != "" && strings.EqualFold(path, currentPath) {
			return candidate
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s_%d", base, i)
	}
}

// LoadTemplate reads a single template by ID.
func (s *Storage) LoadTemplate(templateID string) (*Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, tpl, err := s.findTemplateFileLocked(s.TemplatesDir, templateID)
	return tpl, err
}

// SaveTemplate saves or updates a template in data/templates/<translit_title>.json,
// removing any previous file for the same template ID if the filename changed.
func (s *Storage) SaveTemplate(template *Template) (*Template, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if template.ID == "" {
		template.ID = GenerateUUID()
	}
	if template.UpdatedAt == "" {
		template.UpdatedAt = NowISO()
	}

	oldPath, _, err := s.findTemplateFileLocked(s.TemplatesDir, template.ID)
	if err != nil {
		return nil, err
	}

	newFileBase := s.uniqueTemplateFilenameLocked(template.Title, oldPath)
	newPath := filepath.Join(s.TemplatesDir, newFileBase+".json")

	toSave := *template
	toSave.FileName = ""
	if err := s.safeWriteJSON(newPath, &toSave); err != nil {
		return nil, err
	}

	if oldPath != "" && !strings.EqualFold(oldPath, newPath) {
		_ = os.Remove(oldPath)
	} else if oldPath != "" && oldPath != newPath && strings.EqualFold(oldPath, newPath) {
		_ = os.Rename(oldPath, newPath)
	}

	template.FileName = newFileBase
	s.invalidateTemplatesCache()

	return template, nil
}

// DuplicateTemplate creates a copy of an existing template with a new ID.
func (s *Storage) DuplicateTemplate(templateID string) (*Template, error) {
	tpl, err := s.LoadTemplate(templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, fmt.Errorf("template not found: %s", templateID)
	}

	newTpl := *tpl
	newTpl.ID = GenerateUUID()
	newTpl.Title = tpl.Title + " (копия)"
	if tpl.Trigger != "" {
		newTpl.Trigger = tpl.Trigger + "_copy"
	}
	newTpl.UpdatedAt = NowISO()

	return s.SaveTemplate(&newTpl)
}

// MoveTemplate updates a template's parent folder.
func (s *Storage) MoveTemplate(templateID string, newFolderID *string) (*Template, error) {
	tpl, err := s.LoadTemplate(templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, fmt.Errorf("template not found: %s", templateID)
	}

	tpl.FolderID = newFolderID
	tpl.UpdatedAt = NowISO()
	return s.SaveTemplate(tpl)
}

// RenameTemplate updates a template's title.
func (s *Storage) RenameTemplate(templateID string, newTitle string) (*Template, error) {
	tpl, err := s.LoadTemplate(templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, fmt.Errorf("template not found: %s", templateID)
	}

	tpl.Title = strings.TrimSpace(newTitle)
	tpl.UpdatedAt = NowISO()
	return s.SaveTemplate(tpl)
}

// DeleteTemplate deletes a template either softly (to trash) or permanently.
func (s *Storage) DeleteTemplate(templateID string, soft bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, _, err := s.findTemplateFileLocked(s.TemplatesDir, templateID)
	if err != nil {
		return err
	}
	if src == "" {
		return fmt.Errorf("template file not found for id: %s", templateID)
	}

	if soft {
		_ = os.MkdirAll(s.TrashTemplatesDir, 0755)
		dest := filepath.Join(s.TrashTemplatesDir, filepath.Base(src))
		_ = os.Remove(dest)
		err = os.Rename(src, dest)
	} else {
		err = os.Remove(src)
	}
	if err == nil {
		s.invalidateTemplatesCache()
	}
	return err
}

// RestoreTemplate restores a softly-deleted template from trash back to templates.
func (s *Storage) RestoreTemplate(templateID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, tpl, err := s.findTemplateFileLocked(s.TrashTemplatesDir, templateID)
	if err != nil {
		return err
	}
	if src == "" || tpl == nil {
		return fmt.Errorf("trashed template file not found for id: %s", templateID)
	}

	destBase := s.uniqueTemplateFilenameLocked(tpl.Title, "")
	dest := filepath.Join(s.TemplatesDir, destBase+".json")
	_ = os.Remove(dest)
	if err := os.Rename(src, dest); err != nil {
		return err
	}
	s.invalidateTemplatesCache()
	return nil
}

// ListTrash returns all templates currently in the trash.
func (s *Storage) ListTrash() ([]Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	files, err := os.ReadDir(s.TrashTemplatesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Template{}, nil
		}
		return nil, err
	}

	var templates []Template
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		path := filepath.Join(s.TrashTemplatesDir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var t Template
		if err := json.Unmarshal(data, &t); err == nil {
			t.FileName = strings.TrimSuffix(file.Name(), ".json")
			templates = append(templates, t)
		}
	}

	return templates, nil
}

// EmptyTrash deletes all templates in the trash permanently and returns the count.
func (s *Storage) EmptyTrash() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	files, err := os.ReadDir(s.TrashTemplatesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	count := 0
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".json") {
			path := filepath.Join(s.TrashTemplatesDir, file.Name())
			if err := os.Remove(path); err == nil {
				count++
			}
		}
	}

	return count, nil
}

// LoadSettings loads settings from settings.json or returns defaults.
func (s *Storage) LoadSettings() (Settings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	def := DefaultSettings()
	if _, err := os.Stat(s.SettingsFile); os.IsNotExist(err) {
		return def, nil
	}

	data, err := os.ReadFile(s.SettingsFile)
	if err != nil {
		return def, nil
	}

	loaded := def
	if err := json.Unmarshal(data, &loaded); err != nil {
		return def, nil
	}

	if loaded.Theme == "" {
		loaded.Theme = def.Theme
	}
	if loaded.FontSize <= 0 {
		loaded.FontSize = def.FontSize
	}
	if loaded.HotkeyToggle == "" {
		loaded.HotkeyToggle = def.HotkeyToggle
	}
	if loaded.HotkeySearch == "" {
		loaded.HotkeySearch = def.HotkeySearch
	}
	if loaded.HotkeyCapture == "" {
		loaded.HotkeyCapture = def.HotkeyCapture
	}
	if loaded.HotkeyFolders == "" {
		loaded.HotkeyFolders = def.HotkeyFolders
	}
	if loaded.BackupKeepDays <= 0 {
		loaded.BackupKeepDays = def.BackupKeepDays
	}
	if len(loaded.Delimiters) == 0 {
		loaded.Delimiters = def.Delimiters
	}
	if loaded.DefaultPasteDelayMs <= 0 {
		loaded.DefaultPasteDelayMs = def.DefaultPasteDelayMs
	}
	if loaded.DefaultRestoreDelayMs <= 0 {
		loaded.DefaultRestoreDelayMs = def.DefaultRestoreDelayMs
	}

	return loaded, nil
}

// SaveSettings saves settings to settings.json.
func (s *Storage) SaveSettings(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.safeWriteJSON(s.SettingsFile, settings)
}

// LoadStats loads stats from stats.json or returns default.
func (s *Storage) LoadStats() (Stats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	def := DefaultStats()
	if _, err := os.Stat(s.StatsFile); os.IsNotExist(err) {
		return def, nil
	}

	data, err := os.ReadFile(s.StatsFile)
	if err != nil {
		return def, nil
	}

	var loaded Stats
	if err := json.Unmarshal(data, &loaded); err != nil {
		return def, nil
	}
	if loaded.TemplatesUsage == nil {
		loaded.TemplatesUsage = make(map[string]int)
	}
	if loaded.DailyUsage == nil {
		loaded.DailyUsage = make(map[string]int)
	}

	return loaded, nil
}

// SaveStats writes stats to stats.json.
func (s *Storage) SaveStats(stats Stats) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.safeWriteJSON(s.StatsFile, stats)
}

// LoadCalcPresets loads user-defined calculator presets.
func (s *Storage) LoadCalcPresets() ([]CalcPreset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, err := os.Stat(s.CalcPresetsFile); os.IsNotExist(err) {
		return []CalcPreset{}, nil
	}
	data, err := os.ReadFile(s.CalcPresetsFile)
	if err != nil {
		return nil, err
	}
	var presets []CalcPreset
	if err := json.Unmarshal(data, &presets); err != nil {
		return []CalcPreset{}, nil
	}
	return presets, nil
}

// SaveCalcPreset adds or updates a custom calculator preset.
func (s *Storage) SaveCalcPreset(preset CalcPreset) (CalcPreset, error) {
	if preset.ID == "" {
		preset.ID = "cp_" + GenerateUUID()[:8]
	}
	presets, err := s.LoadCalcPresets()
	if err != nil {
		presets = []CalcPreset{}
	}
	updated := false
	for i := range presets {
		if presets[i].ID == preset.ID {
			presets[i] = preset
			updated = true
			break
		}
	}
	if !updated {
		presets = append(presets, preset)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.safeWriteJSON(s.CalcPresetsFile, presets); err != nil {
		return preset, err
	}
	return preset, nil
}

// DeleteCalcPreset removes a custom calculator preset by ID.
func (s *Storage) DeleteCalcPreset(id string) error {
	presets, err := s.LoadCalcPresets()
	if err != nil {
		return err
	}
	var remaining []CalcPreset
	for _, p := range presets {
		if p.ID != id {
			remaining = append(remaining, p)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.safeWriteJSON(s.CalcPresetsFile, remaining)
}

// LoadScalePresets loads user-defined clinical scale presets.
func (s *Storage) LoadScalePresets() ([]ScalePreset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, err := os.Stat(s.ScalePresetsFile); os.IsNotExist(err) {
		return []ScalePreset{}, nil
	}
	data, err := os.ReadFile(s.ScalePresetsFile)
	if err != nil {
		return nil, err
	}
	var presets []ScalePreset
	if err := json.Unmarshal(data, &presets); err != nil {
		return []ScalePreset{}, nil
	}
	return presets, nil
}

// SaveScalePreset adds or updates a custom scale preset.
func (s *Storage) SaveScalePreset(preset ScalePreset) (ScalePreset, error) {
	if preset.ID == "" {
		preset.ID = "sp_" + GenerateUUID()[:8]
	}
	presets, err := s.LoadScalePresets()
	if err != nil {
		presets = []ScalePreset{}
	}
	updated := false
	for i := range presets {
		if presets[i].ID == preset.ID {
			presets[i] = preset
			updated = true
			break
		}
	}
	if !updated {
		presets = append(presets, preset)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.safeWriteJSON(s.ScalePresetsFile, presets); err != nil {
		return preset, err
	}
	return preset, nil
}

// DeleteScalePreset removes a custom scale preset by ID.
func (s *Storage) DeleteScalePreset(id string) error {
	presets, err := s.LoadScalePresets()
	if err != nil {
		return err
	}
	var remaining []ScalePreset
	for _, p := range presets {
		if p.ID != id {
			remaining = append(remaining, p)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.safeWriteJSON(s.ScalePresetsFile, remaining)
}

// RecordUsage records template insertion in statistics.
func (s *Storage) RecordUsage(templateID string) error {
	stats, err := s.LoadStats()
	if err != nil {
		stats = DefaultStats()
	}

	stats.TotalInserts++
	stats.TemplatesUsage[templateID]++
	today := time.Now().Format("2006-01-02")
	stats.DailyUsage[today]++

	return s.SaveStats(stats)
}

// CreateDailyBackup creates a daily snapshot of folders, settings, stats, and templates
// without blocking concurrent template or folder reads.
func (s *Storage) CreateDailyBackup(force bool) (string, error) {
	s.backupMu.Lock()
	defer s.backupMu.Unlock()

	today := time.Now().Format("2006-01-02")
	backupDir := filepath.Join(s.BackupsDir, today)

	// Always prune backups older than BackupKeepDays even if today's snapshot already exists
	s.pruneOldBackupsLocked(today)

	if fi, err := os.Stat(backupDir); err == nil && fi.IsDir() && !force {
		return backupDir, nil
	}

	tmpDir := backupDir + ".tmp"
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return "", err
	}

	// Copy data files
	for _, fname := range []string{"folders.json", "settings.json", "stats.json"} {
		src := filepath.Join(s.BaseDir, fname)
		if _, err := os.Stat(src); err == nil {
			dest := filepath.Join(tmpDir, fname)
			_ = copyFile(src, dest)
		}
	}

	// Copy templates directory
	destTemplates := filepath.Join(tmpDir, "templates")
	_ = copyDir(s.TemplatesDir, destTemplates)

	_ = os.RemoveAll(backupDir)
	if err := os.Rename(tmpDir, backupDir); err != nil {
		return "", err
	}

	return backupDir, nil
}

func (s *Storage) pruneOldBackupsLocked(todayStr string) {
	keepDays := DefaultSettings().BackupKeepDays
	if data, err := os.ReadFile(s.SettingsFile); err == nil {
		var st Settings
		if json.Unmarshal(data, &st) == nil && st.BackupKeepDays > 0 {
			keepDays = st.BackupKeepDays
		}
	}
	if keepDays <= 0 {
		keepDays = 7
	}

	todayTime, err := time.Parse("2006-01-02", todayStr)
	if err != nil {
		todayTime = time.Now()
	}
	cutoff := todayTime.AddDate(0, 0, -(keepDays - 1))

	entries, err := os.ReadDir(s.BackupsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirDate, err := time.Parse("2006-01-02", entry.Name())
		if err != nil {
			continue // ignore non-date folders
		}
		if dirDate.Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(s.BackupsDir, entry.Name()))
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// SeedDefaultTemplatesIfEmpty seeds realistic medical and administrative templates if storage is empty.
func (s *Storage) SeedDefaultTemplatesIfEmpty() (bool, error) {
	existingFolders, err := s.LoadFolders()
	if err != nil {
		return false, err
	}
	existingTemplates, err := s.LoadTemplates()
	if err != nil {
		return false, err
	}
	if len(existingFolders) > 0 || len(existingTemplates) > 0 {
		return false, nil
	}

	fInbox := Folder{ID: "f_inbox", Name: "Входящие", Enabled: true, SortOrder: 0}
	fUS := Folder{ID: "f_us", Name: "Ультразвуковая диагностика", Enabled: true, SortOrder: 1}
	fTherapy := Folder{ID: "f_therapy", Name: "Терапия и обследования", Enabled: true, SortOrder: 2}
	fAdmin := Folder{ID: "f_admin", Name: "Административные", Enabled: true, SortOrder: 3}
	if err := s.SaveFolders([]Folder{fInbox, fUS, fTherapy, fAdmin}); err != nil {
		return false, err
	}

	// 1. Template: УЗИ сонных артерий (NASCET)
	tCarotid := &Template{
		ID:       "t_carotid",
		Title:    "УЗИ сонных артерий (NASCET)",
		FolderID: &fUS.ID,
		Trigger:  "сон",
		Blocks: []Block{
			{ID: "hdr_1", Type: "text", Content: "ПРОТОКОЛ ДУПЛЕКСНОГО СКАНИРОВАНИЯ СОННЫХ АРТЕРИЙ\nПациент: "},
			{ID: "patient_name", Type: "input", Label: "ФИО пациента", Required: true, Default: "Иванов И.И.", Emit: BoolPtr(true)},
			{ID: "hdr_2", Type: "text", Content: "\nАтеросклеротическая бляшка: "},
			{
				ID:       "has_plaque",
				Type:     "radio",
				Label:    "Наличие бляшки",
				Required: true,
				Default:  "Есть",
				Options: []Option{
					{Label: "Нет", Output: "бляшек не выявлено"},
					{Label: "Есть", Output: "визуализируется атеросклеротическая бляшка"},
				},
				Emit: BoolPtr(true),
			},
			{
				ID:      "plaque_type",
				Type:    "radio",
				Label:   "Структура бляшки",
				Default: "Однородная",
				Prefix:  " (эхоструктура: ",
				Suffix:  ")",
				Options: []Option{
					{Label: "Однородная", Output: "однородная гиперэхогенная, стабильная"},
					{Label: "Гетерогенная", Output: "гетерогенная с кальцинозом"},
				},
				ShowIf: &ShowIf{FieldID: "has_plaque", Equals: "Есть"},
				Emit:   BoolPtr(true),
			},
			{
				ID:        "d_stenosis",
				Type:      "input",
				Label:     "Остаточный просвет d (мм)",
				Required:  true,
				Default:   "2.0",
				InputType: "number",
				Prefix:    ", d = ",
				Suffix:    " мм",
				ShowIf:    &ShowIf{FieldID: "has_plaque", Equals: "Есть"},
				Emit:      BoolPtr(true),
			},
			{
				ID:        "d_normal",
				Type:      "input",
				Label:     "Исходный просвет D (мм)",
				Required:  true,
				Default:   "6.0",
				InputType: "number",
				Prefix:    ", D = ",
				Suffix:    " мм",
				ShowIf:    &ShowIf{FieldID: "has_plaque", Equals: "Есть"},
				Emit:      BoolPtr(true),
			},
			{
				ID:        "nascet_calc",
				Type:      "calc",
				Label:     "NASCET %",
				Preset:    StringPtr("nascet"),
				Precision: 1,
				Unit:      "%",
				Prefix:    ", стеноз NASCET: ",
				ShowIf:    &ShowIf{FieldID: "has_plaque", Equals: "Есть"},
				Emit:      BoolPtr(true),
			},
			{ID: "tail_1", Type: "text", Content: ".\nЗаключение: данные соответствуют клинической картине."},
		},
	}

	// 2. Template: Антропометрия и расчет ИМТ
	tBMI := &Template{
		ID:       "t_bmi",
		Title:    "Антропометрия и расчет ИМТ",
		FolderID: &fTherapy.ID,
		Trigger:  "имт",
		Blocks: []Block{
			{ID: "bmi_hdr", Type: "text", Content: "АНТРОПОМЕТРИЧЕСКИЕ ДАННЫЕ:\n"},
			{ID: "weight", Type: "input", Label: "Масса тела (кг)", InputType: "number", Default: "75", Suffix: " кг", Required: true},
			{ID: "height", Type: "input", Label: "Рост (см)", InputType: "number", Default: "178", Suffix: " см", Required: true},
			{ID: "bmi_calc", Type: "calc", Preset: StringPtr("bmi"), Precision: 1, Unit: " кг/м²", Prefix: "Индекс массы тела (ИМТ): "},
			{ID: "bsa_calc", Type: "calc", Formula: "0.007184 * ({weight} ** 0.425) * ({height} ** 0.725)", Precision: 2, Unit: " м²", Prefix: "Площадь поверхности тела: "},
		},
	}

	// 3. Template: Запись на прием
	tVisit := &Template{
		ID:       "t_visit",
		Title:    "Запись пациента на прием",
		FolderID: &fAdmin.ID,
		Trigger:  ";зап",
		Blocks: []Block{
			{ID: "vis_hdr", Type: "text", Content: "Уведомление для пациента:\nВы записаны на прием в консультативное отделение.\nДата: "},
			{ID: "vis_date", Type: "date", Format: "%d.%m.%Y"},
			{ID: "vis_time", Type: "input", Label: "Время визита", Default: "10:30", AutoTimeFormat: true, Prefix: " в "},
			{ID: "vis_room", Type: "input", Label: "Кабинет №", Default: "204", Prefix: ", каб. "},
			{ID: "vis_tail", Type: "text", Content: ".\nПри себе иметь документ, удостоверяющий личность."},
		},
	}

	_, _ = s.SaveTemplate(tCarotid)
	_, _ = s.SaveTemplate(tBMI)
	_, _ = s.SaveTemplate(tVisit)

	return true, nil
}

// =====================================================================
// Notes & Note Images Storage
// =====================================================================

// LoadNotes loads all saved user notes from notes.json.
func (s *Storage) LoadNotes() ([]Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, err := os.ReadFile(s.NotesFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []Note{}, nil
		}
		return nil, err
	}
	var notes []Note
	if err := json.Unmarshal(data, &notes); err != nil {
		return []Note{}, nil
	}
	for i := range notes {
		if notes[i].Tags == nil {
			notes[i].Tags = []string{}
		}
		if notes[i].Images == nil {
			notes[i].Images = []string{}
		}
	}
	return notes, nil
}

// SaveNotes persists the full notes slice to notes.json.
func (s *Storage) SaveNotes(notes []Note) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if notes == nil {
		notes = []Note{}
	}
	return s.safeWriteJSON(s.NotesFile, notes)
}

// SaveNote creates or updates a single note and returns the saved Note.
func (s *Storage) SaveNote(note Note) (Note, error) {
	notes, err := s.LoadNotes()
	if err != nil {
		notes = []Note{}
	}
	now := time.Now().Format(time.RFC3339)
	if strings.TrimSpace(note.ID) == "" {
		note.ID = GenerateUUID()
		note.CreatedAt = now
	}
	if note.CreatedAt == "" {
		note.CreatedAt = now
	}
	note.UpdatedAt = now
	if note.Tags == nil {
		note.Tags = []string{}
	}
	if note.Images == nil {
		note.Images = []string{}
	}

	updated := false
	for i := range notes {
		if notes[i].ID == note.ID {
			if notes[i].CreatedAt != "" {
				note.CreatedAt = notes[i].CreatedAt
			}
			notes[i] = note
			updated = true
			break
		}
	}
	if !updated {
		notes = append([]Note{note}, notes...)
	}

	if err := s.SaveNotes(notes); err != nil {
		return Note{}, err
	}
	return note, nil
}

// DeleteNote removes a note by ID (and cleans up unreferenced images).
func (s *Storage) DeleteNote(id string) (bool, error) {
	notes, err := s.LoadNotes()
	if err != nil {
		return false, err
	}
	var targetImages []string
	var next []Note
	found := false
	for _, n := range notes {
		if n.ID == id {
			found = true
			targetImages = append(targetImages, n.Images...)
			continue
		}
		next = append(next, n)
	}
	if !found {
		return false, nil
	}
	if err := s.SaveNotes(next); err != nil {
		return false, err
	}
	// Remove unreferenced images
	stillUsed := make(map[string]bool)
	for _, n := range next {
		for _, img := range n.Images {
			stillUsed[img] = true
		}
	}
	for _, img := range targetImages {
		if !stillUsed[img] && img != "" {
			_ = os.Remove(filepath.Join(s.NotesImagesDir, filepath.Base(img)))
		}
	}
	return true, nil
}

// SaveNoteImage decodes a base64 (or data URL) JPEG/PNG image and stores it in data/notes_images/.
func (s *Storage) SaveNoteImage(filename string, base64Data string) (string, error) {
	raw := strings.TrimSpace(base64Data)
	ext := strings.ToLower(filepath.Ext(filename))
	if strings.HasPrefix(raw, "data:") {
		parts := strings.SplitN(raw, ",", 2)
		if len(parts) == 2 {
			meta := strings.ToLower(parts[0])
			if ext == "" {
				if strings.Contains(meta, "image/png") {
					ext = ".png"
				} else if strings.Contains(meta, "image/jpeg") || strings.Contains(meta, "image/jpg") {
					ext = ".jpg"
				}
			}
			raw = parts[1]
		}
	}
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return "", fmt.Errorf("поддерживаются только изображения PNG и JPEG")
	}

	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", err
	}
	if len(decoded) == 0 {
		return "", fmt.Errorf("пустое изображение")
	}

	if err := os.MkdirAll(s.NotesImagesDir, 0755); err != nil {
		return "", err
	}
	storedName := fmt.Sprintf("note_%s%s", GenerateUUID()[:12], ext)
	fullPath := filepath.Join(s.NotesImagesDir, storedName)
	if err := os.WriteFile(fullPath, decoded, 0644); err != nil {
		return "", err
	}
	return storedName, nil
}

// GetNoteImageDataURL reads a stored note image and returns a data:image/...;base64,... URL.
func (s *Storage) GetNoteImageDataURL(filename string) (string, error) {
	base := filepath.Base(strings.TrimSpace(filename))
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("invalid image filename")
	}
	fullPath := filepath.Join(s.NotesImagesDir, base)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", err
	}
	mime := "image/png"
	ext := strings.ToLower(filepath.Ext(base))
	if ext == ".jpg" || ext == ".jpeg" {
		mime = "image/jpeg"
	}
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(data)), nil
}
