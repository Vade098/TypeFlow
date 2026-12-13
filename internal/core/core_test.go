package core

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// =====================================================================
// 1. Tests for Condition Checking and show_if
// =====================================================================

func TestCheckCondition_NoCondition(t *testing.T) {
	block := Block{ID: "b1", Type: "text", Content: "Test"}
	if !CheckCondition(block, map[string]any{}) {
		t.Errorf("expected CheckCondition to be true with no condition")
	}
}

func TestCheckCondition_StringMatch(t *testing.T) {
	block := Block{
		ID:      "b2",
		Type:    "text",
		Content: "Pathology details",
		ShowIf:  &ShowIf{FieldID: "has_pathology", Equals: "yes"},
	}
	if !CheckCondition(block, map[string]any{"has_pathology": "yes"}) {
		t.Errorf("expected CheckCondition to be true when matching string")
	}
	if CheckCondition(block, map[string]any{"has_pathology": "no"}) {
		t.Errorf("expected CheckCondition to be false when non-matching string")
	}
	if CheckCondition(block, map[string]any{}) {
		t.Errorf("expected CheckCondition to be false when variable missing")
	}
}

func TestCheckCondition_Boolean(t *testing.T) {
	block := Block{
		ID:      "b3",
		Type:    "text",
		Content: "Contrast details",
		ShowIf:  &ShowIf{FieldID: "contrast", Equals: true},
	}
	if !CheckCondition(block, map[string]any{"contrast": true}) {
		t.Errorf("expected CheckCondition to be true for bool true")
	}
	if !CheckCondition(block, map[string]any{"contrast": "true"}) {
		t.Errorf("expected CheckCondition to be true for string 'true'")
	}
	if CheckCondition(block, map[string]any{"contrast": false}) {
		t.Errorf("expected CheckCondition to be false for bool false")
	}
	if CheckCondition(block, map[string]any{}) {
		t.Errorf("expected CheckCondition to be false when variable missing")
	}
}

func TestCheckCondition_List(t *testing.T) {
	block := Block{
		ID:      "b4",
		Type:    "text",
		Content: "Grade 2 or 3",
		ShowIf:  &ShowIf{FieldID: "grade", Equals: []string{"2", "3"}},
	}
	if !CheckCondition(block, map[string]any{"grade": "2"}) {
		t.Errorf("expected true for grade 2")
	}
	if !CheckCondition(block, map[string]any{"grade": "3"}) {
		t.Errorf("expected true for grade 3")
	}
	if CheckCondition(block, map[string]any{"grade": "1"}) {
		t.Errorf("expected false for grade 1")
	}
}

func TestRenderTemplate_ShowIfHidesBlock(t *testing.T) {
	blocks := []Block{
		{ID: "header", Type: "text", Content: "Header. "},
		{
			ID:      "patho",
			Type:    "text",
			Content: "Visible pathology. ",
			ShowIf:  &ShowIf{FieldID: "show_details", Equals: "yes"},
		},
		{ID: "footer", Type: "text", Content: "Footer."},
	}

	// Condition not met
	renderedHidden := RenderTemplate(blocks, map[string]any{"show_details": "no"})
	expectedHidden := "Header. Footer."
	if renderedHidden != expectedHidden {
		t.Errorf("renderedHidden got %q, want %q", renderedHidden, expectedHidden)
	}

	// Condition met
	renderedVisible := RenderTemplate(blocks, map[string]any{"show_details": "yes"})
	expectedVisible := "Header. Visible pathology. Footer."
	if renderedVisible != expectedVisible {
		t.Errorf("renderedVisible got %q, want %q", renderedVisible, expectedVisible)
	}
}

// =====================================================================
// 2. Tests for Matrix Blocks (matrix_checkbox and matrix_radio)
// =====================================================================

func TestMatrixCheckboxRendering(t *testing.T) {
	rowFormat := "{row}: {values}"
	matrixBlock := Block{
		ID:   "sinuses",
		Type: "matrix_checkbox",
		Rows: []string{"Правая верхнечелюстная пазуха", "Левая верхнечелюстная пазуха"},
		Cols: []string{"норма", "отек слизистой", "жидкость"},
		Vals: map[string]map[string]string{
			"Правая верхнечелюстная пазуха": {
				"отек слизистой": "пристеночное утолщение слизистой",
				"жидкость":       "горизонтальный уровень жидкости",
			},
			"Левая верхнечелюстная пазуха": {
				"отек слизистой": "пристеночное утолщение слизистой",
			},
		},
		RowEmptyVals: map[string]string{
			"Правая верхнечелюстная пазуха": "пневматизирована обычно",
			"Левая верхнечелюстная пазуха":  "пневматизирована обычно",
		},
		Enum:      ", ",
		LastEnum:  " и ",
		RowEnum:   ";\n",
		RowFormat: &rowFormat,
	}

	data := map[string]any{
		"Правая верхнечелюстная пазуха": []string{"отек слизистой", "жидкость"},
		"Левая верхнечелюстная пазуха":  []string{},
	}

	result := RenderMatrixBlock(matrixBlock, data)
	expected := "Правая верхнечелюстная пазуха: пристеночное утолщение слизистой и горизонтальный уровень жидкости;\n" +
		"Левая верхнечелюстная пазуха: пневматизирована обычно"
	if result != expected {
		t.Errorf("matrix checkbox got %q, want %q", result, expected)
	}
}

func TestMatrixRadioRendering(t *testing.T) {
	rowFormat := "{row}: {values}"
	matrixBlock := Block{
		ID:   "liver_segments",
		Type: "matrix_radio",
		Rows: []string{"S1", "S2"},
		Cols: []string{"норма", "киста", "гемангиома"},
		Vals: map[string]map[string]string{
			"S1": {"киста": "киста 12 мм", "гемангиома": "гемангиома 15 мм"},
			"S2": {"киста": "киста 8 мм", "гемангиома": "гемангиома 20 мм"},
		},
		RowEmptyVals: map[string]string{"S1": "без очагов", "S2": "без очагов"},
		RowEnum:      "; ",
		RowFormat:    &rowFormat,
	}

	data := map[string]any{
		"S1": "киста",
		"S2": "норма",
	}

	result := RenderMatrixBlock(matrixBlock, data)
	expected := "S1: киста 12 мм; S2: норма"
	if result != expected {
		t.Errorf("matrix radio got %q, want %q", result, expected)
	}
}

func TestMatrixInFullTemplate(t *testing.T) {
	rowFormat := "{row} - {values}."
	blocks := []Block{
		{ID: "t1", Type: "text", Content: "Придаточные пазухи носа:\n"},
		{
			ID:   "sinuses",
			Type: "matrix_checkbox",
			Rows: []string{"Лобные пазухи"},
			Cols: []string{"норма", "завуалированы"},
			Vals: map[string]map[string]string{
				"Лобные пазухи": {"завуалированы": "субтотальное затемнение"},
			},
			RowEmptyVals: map[string]string{"Лобные пазухи": "пневматизация сохранена"},
			RowFormat:    &rowFormat,
		},
	}

	rendered := RenderTemplate(blocks, map[string]any{"sinuses": map[string]any{"Лобные пазухи": []string{}}})
	expected := "Придаточные пазухи носа:\nЛобные пазухи - пневматизация сохранена."
	if rendered != expected {
		t.Errorf("rendered got %q, want %q", rendered, expected)
	}
}

func TestMatrixCheckbox2DList(t *testing.T) {
	block := Block{
		ID:   "matrix_2d",
		Type: "matrix_checkbox",
		Rows: []string{"Сегмент 1", "Сегмент 2"},
		Cols: []string{"Отек", "Инфильтрация"},
		Vals: [][]string{
			{"отек в S1", "инфильтрация в S1"},
			{"отек в S2", "инфильтрация в S2"},
		},
		RowEmptyVals: map[string]string{"Сегмент 1": "норма S1", "Сегмент 2": "норма S2"},
		Enum:         ", ",
		RowEnum:      ";\n",
	}

	data := map[string]any{
		"Сегмент 1": []string{"Отек", "Инфильтрация"},
		"Сегмент 2": []string{},
	}

	result := RenderMatrixBlock(block, data)
	expected := "отек в S1, инфильтрация в S1;\nнорма S2"
	if result != expected {
		t.Errorf("matrix 2d got %q, want %q", result, expected)
	}
}

// =====================================================================
// 3. Tests for Text Rendering, Inputs, Radios, Dates
// =====================================================================

func TestVariableSubstitution(t *testing.T) {
	blocks := []Block{
		{ID: "t1", Type: "text", Content: "Пациент: {patient_name}, возраст: {age} лет."},
	}
	rendered := RenderTemplate(blocks, map[string]any{"patient_name": "Иванов И.И.", "age": 45})
	expected := "Пациент: Иванов И.И., возраст: 45 лет."
	if rendered != expected {
		t.Errorf("got %q, want %q", rendered, expected)
	}
}

func TestInputBlockPrefixSuffixAndAutoTime(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"1331", "13:31"},
		{"13 31", "13:31"},
		{" 13 31 ", "13:31"},
		{"930", "09:30"},
		{"9 30", "09:30"},
		{"12:00", "12:00"},
	}
	for _, c := range cases {
		got := FormatAutoTime(c.input)
		if got != c.expected {
			t.Errorf("FormatAutoTime(%q) = %q, want %q", c.input, got, c.expected)
		}
	}

	blocks := []Block{
		{
			ID:             "study_time",
			Type:           "input",
			Prefix:         "Время сканирования: ",
			Suffix:         ".",
			AutoTimeFormat: true,
		},
		{
			ID:     "size",
			Type:   "input",
			Prefix: " Размер: ",
			Suffix: " мм.",
		},
	}

	rendered := RenderTemplate(blocks, map[string]any{"study_time": "1445", "size": "22"})
	expected := "Время сканирования: 14:45. Размер: 22 мм."
	if rendered != expected {
		t.Errorf("got %q, want %q", rendered, expected)
	}
}

func TestRadioBlockMapping(t *testing.T) {
	blocks := []Block{
		{
			ID:   "gallbladder",
			Type: "radio",
			Options: []Option{
				{Label: "Норма", Output: "Желчный пузырь обычных размеров, стенка не утолщена."},
				{Label: "Удален", Output: "Состояние после холецистэктомии."},
			},
			Default: "Норма",
		},
	}

	renderedDefault := RenderTemplate(blocks, map[string]any{})
	if renderedDefault != "Желчный пузырь обычных размеров, стенка не утолщена." {
		t.Errorf("default radio failed: %q", renderedDefault)
	}

	renderedCustom := RenderTemplate(blocks, map[string]any{"gallbladder": "Удален"})
	if renderedCustom != "Состояние после холецистэктомии." {
		t.Errorf("custom radio failed: %q", renderedCustom)
	}
}

func TestDateBlockRendering(t *testing.T) {
	if NormalizeDateFormat("dd.mm.yyyy") != "02.01.2006" {
		t.Errorf("NormalizeDateFormat dd.mm.yyyy got %q", NormalizeDateFormat("dd.mm.yyyy"))
	}
	if NormalizeDateFormat("yyyy-mm-dd HH:MM") != "2006-01-02 15:04" {
		t.Errorf("NormalizeDateFormat yyyy-mm-dd HH:MM got %q", NormalizeDateFormat("yyyy-mm-dd HH:MM"))
	}
	if NormalizeDateFormat("%d.%m.%Y") != "02.01.2006" {
		t.Errorf("NormalizeDateFormat %%d.%%m.%%Y got %q", NormalizeDateFormat("%d.%m.%Y"))
	}

	blocks := []Block{
		{ID: "date_field", Type: "date", Format: "dd.mm.yyyy"},
		{ID: "txt", Type: "text", Content: "Протокол исследования от {date_field}."},
	}

	rendered := RenderTemplate(blocks, map[string]any{"date_field": "17.11.2026"})
	expected := "Протокол исследования от 17.11.2026."
	if rendered != expected {
		t.Errorf("got %q, want %q", rendered, expected)
	}
}

// =====================================================================
// 4. Tests for Calculator and Presets
// =====================================================================

func TestCalcNascet(t *testing.T) {
	if CalcNascet(2.0, 10.0) != 80.0 {
		t.Errorf("CalcNascet(2, 10) = %v, want 80.0", CalcNascet(2.0, 10.0))
	}
	if CalcNascet(10.0, 10.0) != 0.0 {
		t.Errorf("CalcNascet(10, 10) = %v, want 0.0", CalcNascet(10.0, 10.0))
	}
	if CalcNascet(0.0, 10.0) != 100.0 {
		t.Errorf("CalcNascet(0, 10) = %v, want 100.0", CalcNascet(0.0, 10.0))
	}
	if CalcNascet(2.0, 0.0) != 0.0 {
		t.Errorf("CalcNascet(2, 0) = %v, want 0.0", CalcNascet(2.0, 0.0))
	}
}

func TestCalcEllipsoidVolume(t *testing.T) {
	volCm := CalcEllipsoidVolume(3.0, 4.0, 5.0, "cm", "cm3")
	expected := (math.Pi / 6.0) * 60.0
	if math.Abs(volCm-expected) > 0.001 {
		t.Errorf("CalcEllipsoidVolume(3, 4, 5, cm) = %v, want %v", volCm, expected)
	}

	volMm := CalcEllipsoidVolume(30.0, 40.0, 50.0, "mm", "cm3")
	if math.Abs(volMm-expected) > 0.001 {
		t.Errorf("CalcEllipsoidVolume(30, 40, 50, mm) = %v, want %v", volMm, expected)
	}
}

func TestCalcBMI(t *testing.T) {
	bmi1 := CalcBMI(70, 1.75)
	if math.Abs(bmi1-22.86) > 0.01 {
		t.Errorf("CalcBMI(70, 1.75) = %v, want ~22.86", bmi1)
	}

	bmi2 := CalcBMI(70, 175)
	if math.Abs(bmi2-22.86) > 0.01 {
		t.Errorf("CalcBMI(70, 175) = %v, want ~22.86", bmi2)
	}
}

func TestCalcAdrenalWashout(t *testing.T) {
	apw := CalcAdrenalAPW(100, 40, 20)
	if apw != 75.0 {
		t.Errorf("CalcAdrenalAPW(100, 40, 20) = %v, want 75.0", apw)
	}

	rpw := CalcAdrenalRPW(100, 40)
	if rpw != 60.0 {
		t.Errorf("CalcAdrenalRPW(100, 40) = %v, want 60.0", rpw)
	}
}

func TestCalcRECIST(t *testing.T) {
	lesions := []any{15.5, 20.0, 12.3}
	if math.Abs(CalcRECIST(lesions)-47.8) > 0.001 {
		t.Errorf("CalcRECIST = %v, want 47.8", CalcRECIST(lesions))
	}
}

func TestSafeFormulaEvaluator(t *testing.T) {
	res, err := EvaluateFormula("(a + b) * c / 2", map[string]any{"a": 10, "b": 20, "c": 4})
	if err != nil || res != 60.0 {
		t.Errorf("EvaluateFormula = %v, err = %v, want 60.0", res, err)
	}

	res2, err := EvaluateFormula("round(sqrt(val), 2)", map[string]any{"val": 50})
	if err != nil || math.Abs(res2-7.07) > 0.01 {
		t.Errorf("EvaluateFormula = %v, err = %v, want ~7.07", res2, err)
	}

	prec := 1
	resNascet, err := Calculate("nascet", map[string]any{"d_stenosis": 3, "d_normal": 10}, &prec)
	if err != nil || resNascet != 70.0 {
		t.Errorf("Calculate nascet = %v, want 70.0", resNascet)
	}
}

func TestSafeEvaluatorSecurity(t *testing.T) {
	_, err1 := EvaluateFormula("__import__('os').system('dir')", nil)
	if err1 == nil {
		t.Errorf("expected error for python import")
	}

	_, err2 := EvaluateFormula("open('secret.txt').read()", nil)
	if err2 == nil {
		t.Errorf("expected error for file read")
	}
}

func TestCalcBlockInTemplate(t *testing.T) {
	preset := "ellipsoid_mm"
	blocks := []Block{
		{ID: "a", Type: "input", Default: "30"},
		{ID: "b", Type: "input", Default: "40"},
		{ID: "c", Type: "input", Default: "50"},
		{
			ID:        "volume",
			Type:      "calc",
			Preset:    &preset,
			Precision: 1,
			Unit:      " см3",
			Prefix:    "Объем: ",
		},
		{ID: "conclusion", Type: "text", Content: "Образование. {volume}."},
	}

	rendered := RenderTemplate(blocks, map[string]any{"a": 30, "b": 40, "c": 50})
	if !strings.Contains(rendered, "Объем: 31.4 см3.") {
		t.Errorf("calc in template got %q, want containing 'Объем: 31.4 см3.'", rendered)
	}
}

func TestCalculatorAstOperatorsAndDivZero(t *testing.T) {
	// Power and unary minus: -2 ** 3 = -8.0
	res1, err := EvaluateFormula("-2 ** 3", nil)
	if err != nil || res1 != -8.0 {
		t.Errorf("-2 ** 3 = %v (err: %v), want -8.0", res1, err)
	}

	res2, err := EvaluateFormula("-(2 + 3) * 2", nil)
	if err != nil || res2 != -10.0 {
		t.Errorf("-(2 + 3) * 2 = %v (err: %v), want -10.0", res2, err)
	}

	// Division by zero
	resDiv, err := EvaluateFormula("10 / 0", nil)
	if err != nil || resDiv != 0.0 {
		t.Errorf("10 / 0 = %v, want 0.0", resDiv)
	}
	resFloor, err := EvaluateFormula("10 // 0", nil)
	if err != nil || resFloor != 0.0 {
		t.Errorf("10 // 0 = %v, want 0.0", resFloor)
	}
	resMod, err := EvaluateFormula("10 % 0", nil)
	if err != nil || resMod != 0.0 {
		t.Errorf("10 %% 0 = %v, want 0.0", resMod)
	}

	// Zero denominator in clinical presets
	if CalcAdrenalAPW(100, 40, 100) != 0.0 {
		t.Errorf("CalcAdrenalAPW zero denom != 0.0")
	}
	if CalcAdrenalRPW(0, 40) != 0.0 {
		t.Errorf("CalcAdrenalRPW zero denom != 0.0")
	}
	if CalcNascet(5, 0) != 0.0 {
		t.Errorf("CalcNascet zero denom != 0.0")
	}
	if CalcBMI(70, 0) != 0.0 {
		t.Errorf("CalcBMI zero denom != 0.0")
	}
}

// =====================================================================
// 5. Tests for Storage (Save, Load, Trash, Backups)
// =====================================================================

func TestStorageFolders(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// Initial empty list
	folders, err := storage.LoadFolders()
	if err != nil || len(folders) != 0 {
		t.Fatalf("expected empty folders, got %d, err: %v", len(folders), err)
	}

	// Save folders
	f1 := Folder{ID: "f1", Name: "КТ Брюшной полости", SortOrder: 1}
	f2 := Folder{ID: "f2", Name: "МРТ Головного мозга", SortOrder: 2}
	if err := storage.SaveFolders([]Folder{f1, f2}); err != nil {
		t.Fatalf("SaveFolders failed: %v", err)
	}

	loaded, err := storage.LoadFolders()
	if err != nil || len(loaded) != 2 {
		t.Fatalf("expected 2 folders, got %d", len(loaded))
	}
	if loaded[0].Name != "КТ Брюшной полости" || loaded[1].Name != "МРТ Головного мозга" {
		t.Errorf("unexpected folder names: %v", loaded)
	}
}

func TestStorageTemplatesAndTrash(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	t1 := &Template{
		ID:      "t1",
		Title:   "КТ ОГК Норма",
		Trigger: "!огк",
		Blocks:  []Block{{ID: "b1", Type: "text", Content: "Легочные поля без очаговых теней."}},
	}
	if _, err := storage.SaveTemplate(t1); err != nil {
		t.Fatalf("SaveTemplate failed: %v", err)
	}

	// Load template by ID
	loadedT1, err := storage.LoadTemplate("t1")
	if err != nil || loadedT1 == nil {
		t.Fatalf("LoadTemplate failed: %v", err)
	}
	if loadedT1.Title != "КТ ОГК Норма" || len(loadedT1.Blocks) != 1 {
		t.Errorf("template data mismatch: %+v", loadedT1)
	}
	if loadedT1.Blocks[0].Content != "Легочные поля без очаговых теней." {
		t.Errorf("block content mismatch: %s", loadedT1.Blocks[0].Content)
	}

	// Soft delete (moves to trash)
	if err := storage.DeleteTemplate("t1", true); err != nil {
		t.Fatalf("DeleteTemplate soft failed: %v", err)
	}
	reloaded, _ := storage.LoadTemplate("t1")
	if reloaded != nil {
		t.Errorf("expected t1 to be deleted from main storage")
	}

	// Verify present in trash
	trash, err := storage.ListTrash()
	if err != nil || len(trash) != 1 || trash[0].ID != "t1" {
		t.Fatalf("expected 1 item in trash with ID t1, got %+v", trash)
	}

	// Restore from trash
	if err := storage.RestoreTemplate("t1"); err != nil {
		t.Fatalf("RestoreTemplate failed: %v", err)
	}
	trashAfter, _ := storage.ListTrash()
	if len(trashAfter) != 0 {
		t.Errorf("expected empty trash after restore, got %d", len(trashAfter))
	}
	restoredT1, _ := storage.LoadTemplate("t1")
	if restoredT1 == nil {
		t.Errorf("expected restored template to be found in main storage")
	}
}

func TestStorageSettingsAndStats(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// Default settings
	settings, err := storage.LoadSettings()
	if err != nil || settings.Theme != "classic-dark" || settings.FontSize != 14 {
		t.Fatalf("default settings mismatch: %+v", settings)
	}

	// Update settings
	settings.Theme = "cream-light"
	settings.FontSize = 16
	settings.DefaultPasteDelayMs = 45
	settings.DefaultRestoreDelayMs = 210
	if err := storage.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	reloaded, _ := storage.LoadSettings()
	if reloaded.Theme != "cream-light" || reloaded.FontSize != 16 ||
		reloaded.DefaultPasteDelayMs != 45 || reloaded.DefaultRestoreDelayMs != 210 {
		t.Fatalf("reloaded settings mismatch: %+v", reloaded)
	}

	// Stats usage tracking
	_ = storage.RecordUsage("t1")
	_ = storage.RecordUsage("t1")
	_ = storage.RecordUsage("t2")

	stats, err := storage.LoadStats()
	if err != nil || stats.TotalInserts != 3 {
		t.Fatalf("stats total inserts mismatch: %+v", stats)
	}
	if stats.TemplatesUsage["t1"] != 2 || stats.TemplatesUsage["t2"] != 1 {
		t.Errorf("stats templates usage mismatch: %+v", stats.TemplatesUsage)
	}
}

func TestStorageDailyBackup(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	t1 := &Template{ID: "t_backup", Title: "Бэкап шаблон"}
	_, _ = storage.SaveTemplate(t1)
	_ = storage.SaveFolders([]Folder{{ID: "f_b", Name: "Папка"}})
	_ = storage.SaveSettings(DefaultSettings())
	_ = storage.RecordUsage("t_backup")

	backupPath, err := storage.CreateDailyBackup(true)
	if err != nil || backupPath == "" {
		t.Fatalf("CreateDailyBackup failed: %v", err)
	}

	// Check files in backup
	for _, fname := range []string{"folders.json", "settings.json", "stats.json"} {
		fPath := filepath.Join(backupPath, fname)
		if _, err := os.Stat(fPath); os.IsNotExist(err) {
			t.Errorf("missing backup file: %s", fPath)
		}
	}
	tplBackupPath := filepath.Join(backupPath, "templates", t1.FileName+".json")
	if _, err := os.Stat(tplBackupPath); os.IsNotExist(err) {
		t.Errorf("missing backup template: %s", tplBackupPath)
	}
}

func TestStorageTrashEmptyAndHardDelete(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	t1 := &Template{ID: "t_del", Title: "Удаляемый шаблон"}
	_, _ = storage.SaveTemplate(t1)

	_ = storage.DeleteTemplate("t_del", true)
	trash, _ := storage.ListTrash()
	if len(trash) != 1 {
		t.Fatalf("expected 1 item in trash")
	}

	count, err := storage.EmptyTrash()
	if err != nil || count != 1 {
		t.Fatalf("EmptyTrash count = %d, err = %v", count, err)
	}
	trashAfter, _ := storage.ListTrash()
	if len(trashAfter) != 0 {
		t.Errorf("trash should be empty, got %d", len(trashAfter))
	}

	// Hard delete directly
	t2 := &Template{ID: "t_hard", Title: "Прямое удаление"}
	_, _ = storage.SaveTemplate(t2)
	if err := storage.DeleteTemplate("t_hard", false); err != nil {
		t.Fatalf("hard delete failed: %v", err)
	}
	reloaded, _ := storage.LoadTemplate("t_hard")
	if reloaded != nil {
		t.Errorf("expected t_hard to be gone")
	}
}

func TestModelsRoundtripSerialization(t *testing.T) {
	block := Block{
		ID:       "b_test",
		Type:     "input",
		Label:    "Толщина среза",
		Required: true,
		Default:  "1.0",
		Prefix:   "Толщина: ",
		Suffix:   " мм",
		ShowIf:   &ShowIf{FieldID: "has_reconstruction", Equals: true},
	}
	folder := Folder{ID: "f_test", Name: "КТ Легких", SortOrder: 5}
	template := Template{
		ID:        "t_test",
		FolderID:  &folder.ID,
		Title:     "Шаблон КТ",
		Trigger:   "!kt",
		Blocks:    []Block{block},
		UpdatedAt: NowISO(),
	}

	bytes, err := json.Marshal(template)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var restored Template
	if err := json.Unmarshal(bytes, &restored); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if restored.ID != template.ID {
		t.Errorf("ID mismatch: %s vs %s", restored.ID, template.ID)
	}
	if restored.FolderID == nil || *restored.FolderID != folder.ID {
		t.Errorf("FolderID mismatch")
	}
	if len(restored.Blocks) != 1 {
		t.Fatalf("Blocks count mismatch: %d", len(restored.Blocks))
	}
	if restored.Blocks[0].Label != "Толщина среза" {
		t.Errorf("Block label mismatch")
	}
	if restored.Blocks[0].ShowIf == nil || restored.Blocks[0].ShowIf.FieldID != "has_reconstruction" {
		t.Errorf("Block ShowIf mismatch: %+v", restored.Blocks[0].ShowIf)
	}
}

func TestStorageAdvancedOperations(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// 1. Folders: Save and Rename
	f1 := Folder{ID: "f1", Name: "Папка 1", SortOrder: 1}
	f2 := Folder{ID: "f2", Name: "Папка 2", SortOrder: 2}
	_ = storage.SaveFolders([]Folder{f1, f2})

	renamedFolder, err := storage.RenameFolder("f1", "Новая папка 1")
	if err != nil || renamedFolder.Name != "Новая папка 1" {
		t.Errorf("RenameFolder failed: %v", err)
	}

	// 2. Template: Save, Duplicate, Rename, Move
	tpl := &Template{
		ID:       "t1",
		Title:    "Шаблон 1",
		FolderID: StringPtr("f1"),
		Trigger:  "ш1",
		Blocks:   []Block{{ID: "b1", Type: "text", Content: "Привет"}},
	}
	_, _ = storage.SaveTemplate(tpl)

	dupTpl, err := storage.DuplicateTemplate("t1")
	if err != nil || dupTpl == nil {
		t.Fatalf("DuplicateTemplate failed: %v", err)
	}
	if dupTpl.ID == "t1" || !strings.Contains(dupTpl.Title, "(копия)") || dupTpl.Trigger != "ш1_copy" {
		t.Errorf("DuplicateTemplate attributes mismatch: %+v", dupTpl)
	}

	renamedTpl, err := storage.RenameTemplate("t1", "Шаблон 1 Переименован")
	if err != nil || renamedTpl.Title != "Шаблон 1 Переименован" {
		t.Errorf("RenameTemplate failed: %v", err)
	}

	movedTpl, err := storage.MoveTemplate("t1", StringPtr("f2"))
	if err != nil || movedTpl.FolderID == nil || *movedTpl.FolderID != "f2" {
		t.Errorf("MoveTemplate failed: %v", err)
	}

	// 3. DeleteFolderAdvanced: without deleting templates (reassigned to nil)
	err = storage.DeleteFolderAdvanced("f2", false, nil)
	if err != nil {
		t.Fatalf("DeleteFolderAdvanced failed: %v", err)
	}
	afterDeleteTpl, _ := storage.LoadTemplate("t1")
	if afterDeleteTpl == nil || afterDeleteTpl.FolderID != nil {
		t.Errorf("expected t1 FolderID to be nil after parent folder deleted without deleteTemplates")
	}

	// 4. DeleteFolderAdvanced: with deleting templates
	_, _ = storage.MoveTemplate("t1", StringPtr("f1"))
	err = storage.DeleteFolderAdvanced("f1", true, nil)
	if err != nil {
		t.Fatalf("DeleteFolderAdvanced with deleteTemplates failed: %v", err)
	}
	afterDeleteTpl2, _ := storage.LoadTemplate("t1")
	if afterDeleteTpl2 != nil {
		t.Errorf("expected t1 to be deleted from main templates directory")
	}
	trashed, _ := storage.ListTrash()
	foundInTrash := false
	for _, tr := range trashed {
		if tr.ID == "t1" {
			foundInTrash = true
			break
		}
	}
	if !foundInTrash {
		t.Errorf("expected t1 to be moved to trash")
	}
}

func TestStorageSeedDefaultTemplatesIfEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// Initial seed on empty storage
	seeded, err := storage.SeedDefaultTemplatesIfEmpty()
	if err != nil || !seeded {
		t.Fatalf("SeedDefaultTemplatesIfEmpty failed: %v, seeded: %v", err, seeded)
	}

	folders, _ := storage.LoadFolders()
	if len(folders) != 4 {
		t.Errorf("expected 4 seeded folders, got %d", len(folders))
	}

	templates, _ := storage.LoadTemplates()
	if len(templates) < 3 {
		t.Errorf("expected at least 3 seeded templates, got %d", len(templates))
	}

	// Second call should return false (already seeded)
	seededAgain, err := storage.SeedDefaultTemplatesIfEmpty()
	if err != nil || seededAgain {
		t.Errorf("second seed should return false, got %v", seededAgain)
	}
}

func TestPhraseImporterUnitHelpers(t *testing.T) {
	// 1. ParsePhraseTokens
	raw := "Text before {#datetime -f dd.mm.yyyy} text middle {#forminput -text Time} text end."
	tokens := ParsePhraseTokens(raw)
	if len(tokens) != 5 {
		t.Fatalf("expected 5 tokens, got %d", len(tokens))
	}
	if tokens[0].Type != "text" || tokens[0].Content != "Text before " {
		t.Errorf("token 0 mismatch: %+v", tokens[0])
	}
	if tokens[1].Type != "macro" || tokens[1].Content != "{#datetime -f dd.mm.yyyy}" {
		t.Errorf("token 1 mismatch: %+v", tokens[1])
	}

	// 2. ParseMacroArgs
	cmd, args, flags := ParseMacroArgs("{#forminput -text Имя пациента -type 0 -required -def Иванов}")
	if cmd != "forminput" {
		t.Errorf("cmd got %s, want forminput", cmd)
	}
	if args["text"] != "Имя пациента" || args["type"] != "0" || args["def"] != "Иванов" {
		t.Errorf("args mismatch: %+v", args)
	}
	if !flags["required"] {
		t.Errorf("expected required flag to be true")
	}

	// 3. DecodeWindows1251
	// "Привет" in CP1251: CF F0 E8 E2 E5 F2
	cp1251Bytes := []byte{0xCF, 0xF0, 0xE8, 0xE2, 0xE5, 0xF2}
	decoded := DecodeWindows1251(cp1251Bytes)
	if decoded != "Привет" {
		t.Errorf("DecodeWindows1251 got %q, want 'Привет'", decoded)
	}
}

func TestCalculatorAdditionalCoverage(t *testing.T) {
	// Functions: abs, min, max, pi
	resAbs, _ := EvaluateFormula("abs(-42)", nil)
	if resAbs != 42.0 {
		t.Errorf("abs(-42) = %v", resAbs)
	}

	resMin, _ := EvaluateFormula("min(10, 5, 20)", nil)
	if resMin != 5.0 {
		t.Errorf("min(10, 5, 20) = %v", resMin)
	}

	resMax, _ := EvaluateFormula("max(10, 5, 20)", nil)
	if resMax != 20.0 {
		t.Errorf("max(10, 5, 20) = %v", resMax)
	}

	resPi, _ := EvaluateFormula("pi", nil)
	if math.Abs(resPi-math.Pi) > 1e-9 {
		t.Errorf("pi = %v, want %v", resPi, math.Pi)
	}

	resSqrtNeg, _ := EvaluateFormula("sqrt(-9)", nil)
	if resSqrtNeg != 0.0 {
		t.Errorf("sqrt(-9) should return 0.0 safely, got %v", resSqrtNeg)
	}

	// Empty formula
	resEmpty, _ := EvaluateFormula("", nil)
	if resEmpty != 0.0 {
		t.Errorf("empty formula = %v", resEmpty)
	}

	// Syntax errors
	_, errSyntax := EvaluateFormula("2 + * 3", nil)
	if errSyntax == nil {
		t.Errorf("expected syntax error for '2 + * 3'")
	}
}

func TestTransliterateFilename(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"КТ брюшной полости", "kt_bryushnoy_polosti"},
		{"Щука, ёлка, подъезд: тест/1*?", "shchuka_yolka_podezd_test1"},
		{"28.11.2026 14:35", "28_11_2026_1435"},
		{"ct-verkhnie_konechnosti", "ct-verkhnie_konechnosti"},
		{"   ///:::   ", "template"},
	}
	for _, tc := range cases {
		got := TransliterateFilename(tc.in)
		if got != tc.want {
			t.Errorf("TransliterateFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStorageRenameDeletesOldFileAndPreservesID(t *testing.T) {
	tmpDir := t.TempDir()
	storage, err := NewStorage(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	folderID := "folder-1"
	t1, err := storage.SaveTemplate(&Template{
		ID:       "uuid-1234",
		Title:    "КТ брюшной полости",
		FolderID: &folderID,
	})
	if err != nil {
		t.Fatalf("SaveTemplate failed: %v", err)
	}
	if t1.FileName != "kt_bryushnoy_polosti" {
		t.Fatalf("expected FileName kt_bryushnoy_polosti, got %q", t1.FileName)
	}
	oldFile := filepath.Join(storage.TemplatesDir, "kt_bryushnoy_polosti.json")
	if _, err := os.Stat(oldFile); os.IsNotExist(err) {
		t.Fatalf("expected %s to exist", oldFile)
	}

	// Create a second template with the same title -> should get _1 suffix
	t2, err := storage.SaveTemplate(&Template{
		ID:    "uuid-5678",
		Title: "КТ брюшной полости",
	})
	if err != nil {
		t.Fatalf("SaveTemplate t2 failed: %v", err)
	}
	if t2.FileName != "kt_bryushnoy_polosti_1" {
		t.Fatalf("expected FileName kt_bryushnoy_polosti_1, got %q", t2.FileName)
	}

	// Rename t1 -> should delete oldFile, create new file, keep ID and FolderID
	renamed, err := storage.RenameTemplate("uuid-1234", "МРТ головного мозга")
	if err != nil {
		t.Fatalf("RenameTemplate failed: %v", err)
	}
	if renamed.ID != "uuid-1234" {
		t.Errorf("ID changed on rename: %q", renamed.ID)
	}
	if renamed.FolderID == nil || *renamed.FolderID != folderID {
		t.Errorf("FolderID lost on rename: %v", renamed.FolderID)
	}
	if renamed.FileName != "mrt_golovnogo_mozga" {
		t.Errorf("expected FileName mrt_golovnogo_mozga, got %q", renamed.FileName)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Errorf("old file %s was NOT deleted after rename", oldFile)
	}
	newFile := filepath.Join(storage.TemplatesDir, "mrt_golovnogo_mozga.json")
	if _, err := os.Stat(newFile); os.IsNotExist(err) {
		t.Errorf("new file %s does not exist after rename", newFile)
	}
}

func TestCalcFromMatrixDerivedVariables_Qanadli4Tables(t *testing.T) {
	blocks := []Block{
		// Place calc BEFORE matrices to verify order-independence
		{
			ID:        "qanadli",
			Type:      "calc",
			Formula:   "((r_inc_count + l_inc_count) + 2 * (r_full_count + l_full_count)) / 40 * 100",
			Precision: 1,
			Unit:      "%",
		},
		{
			ID:   "r_inc",
			Type: "matrix_checkbox",
			Rows: []string{"Верхняя доля", "Нижняя доля"},
			Cols: []string{"S1", "S2", "S6"},
		},
		{
			ID:   "r_full",
			Type: "matrix_checkbox",
			Rows: []string{"Верхняя доля", "Нижняя доля"},
			Cols: []string{"S1", "S2", "S6"},
		},
		{
			ID:   "l_inc",
			Type: "matrix_checkbox",
			Rows: []string{"Верхняя доля", "Нижняя доля"},
			Cols: []string{"S1", "S2", "S6"},
		},
		{
			ID:   "l_full",
			Type: "matrix_checkbox",
			Rows: []string{"Верхняя доля", "Нижняя доля"},
			Cols: []string{"S1", "S2", "S6"},
		},
	}

	values := map[string]any{
		"r_inc":  map[string]any{"Верхняя доля": []string{"S1", "S2"}}, // 2 incomplete = 2 pts
		"r_full": map[string]any{"Нижняя доля": []string{"S6"}},        // 1 complete = 2 pts
		"l_inc":  map[string]any{"Верхняя доля": []string{"S1"}},        // 1 incomplete = 1 pt
		"l_full": map[string]any{"Нижняя доля": []string{"S2", "S6"}},  // 2 complete = 4 pts
	}
	// Total score = (2 + 1) + 2*(1 + 2) = 9; 9 / 40 * 100 = 22.5%

	ctx := EvaluateTemplateContext(blocks, values)
	if ctx["r_inc_count"] != 2 {
		t.Fatalf("expected r_inc_count=2, got %v", ctx["r_inc_count"])
	}
	if ctx["r_inc_rows_count"] != 1 {
		t.Fatalf("expected r_inc_rows_count=1, got %v", ctx["r_inc_rows_count"])
	}
	if ctx["r_inc_col_1_count"] != 1 || ctx["r_inc_col_2_count"] != 1 || ctx["r_inc_col_3_count"] != 0 {
		t.Fatalf("unexpected column counts: col1=%v col2=%v col3=%v", ctx["r_inc_col_1_count"], ctx["r_inc_col_2_count"], ctx["r_inc_col_3_count"])
	}
	if ctx["qanadli_num"] != "22.5" {
		t.Fatalf("expected qanadli_num='22.5', got %v", ctx["qanadli_num"])
	}
	if ctx["qanadli"] != "22.5%" {
		t.Fatalf("expected qanadli='22.5%%', got %v", ctx["qanadli"])
	}
}

func TestCalcFromMatrixSumAndRadioAndChainedCalc(t *testing.T) {
	blocks := []Block{
		{
			ID:   "mat_scores",
			Type: "matrix_radio",
			Rows: []string{"Критерий A", "Критерий B"},
			Cols: []string{"Нет", "Умеренно", "Выражено"},
			Vals: map[string]any{
				"Нет":      "0",
				"Умеренно": "1.5",
				"Выражено": "3",
			},
		},
		{
			ID:   "rad_bonus",
			Type: "radio",
			Options: []Option{
				{Label: "нет", Output: "0"},
				{Label: "да", Output: "2"},
			},
		},
		{
			ID:        "total_plus_one",
			Type:      "calc",
			Formula:   "base_sum + 1",
			Precision: 1,
		},
		{
			ID:        "base_sum",
			Type:      "calc",
			Formula:   "mat_scores_sum + rad_bonus_num + mat_scores_col_3_count",
			Precision: 1,
		},
	}

	values := map[string]any{
		"mat_scores": map[string]any{
			"Критерий A": "Умеренно", // 1.5
			"Критерий B": "Выражено", // 3.0 (col 3)
		},
		"rad_bonus": "да", // 2.0
	}

	ctx := EvaluateTemplateContext(blocks, values)
	// base_sum = 4.5 + 2.0 + 1 = 7.5
	if ctx["base_sum_num"] != "7.5" {
		t.Fatalf("expected base_sum_num='7.5', got %v", ctx["base_sum_num"])
	}
	// total_plus_one = 7.5 + 1 = 8.5
	if ctx["total_plus_one_num"] != "8.5" {
		t.Fatalf("expected total_plus_one_num='8.5', got %v", ctx["total_plus_one_num"])
	}
}

func TestCalcWithHiddenMatrixDefaultsToZero(t *testing.T) {
	blocks := []Block{
		{
			ID:      "has_pe",
			Type:    "radio",
			Options: []Option{{Label: "нет", Output: "нет"}, {Label: "есть", Output: "есть"}},
		},
		{
			ID:     "mat_pe",
			Type:   "matrix_checkbox",
			Rows:   []string{"Доля"},
			Cols:   []string{"S1", "S2"},
			ShowIf: &ShowIf{FieldID: "has_pe", Equals: "есть"},
		},
		{
			ID:        "pe_pct",
			Type:      "calc",
			Formula:   "mat_pe_count * 2.5",
			Precision: 1,
			Unit:      "%",
		},
	}

	ctx := EvaluateTemplateContext(blocks, map[string]any{
		"has_pe": "нет",
		"mat_pe": map[string]any{"Доля": []string{"S1", "S2"}},
	})
	if ctx["pe_pct"] != "0.0%" {
		t.Fatalf("expected hidden matrix to contribute 0 (pe_pct='0.0%%'), got %v", ctx["pe_pct"])
	}
}

func TestCheckCondition_CalcOperatorsAndRange(t *testing.T) {
	minVal := 18.5
	maxVal := 24.9
	blocks := []Block{
		{ID: "weight", Type: "input", InputType: "number"},
		{ID: "height", Type: "input", InputType: "number"},
		{
			ID:        "bmi",
			Type:      "calc",
			Preset:    strPtr("bmi"),
			Precision: 1,
		},
		{
			ID:      "snip_normal",
			Type:    "text",
			Content: " ИМТ в пределах нормы.",
			ShowIf:  &ShowIf{FieldID: "bmi", Operator: "range", Min: &minVal, Max: &maxVal},
		},
		{
			ID:      "snip_over",
			Type:    "text",
			Content: " Избыточная масса тела.",
			ShowIf:  &ShowIf{FieldID: "bmi", Operator: "gte", Equals: 25},
		},
		{
			ID:      "snip_under",
			Type:    "text",
			Content: " Дефицит массы тела.",
			ShowIf:  &ShowIf{FieldID: "bmi", Operator: "lt", Equals: 18.5},
		},
		{
			ID:      "snip_exact",
			Type:    "text",
			Content: " (ровно 25)",
			ShowIf:  &ShowIf{FieldID: "bmi", Operator: "eq", Equals: 25},
		},
	}

	// Normal BMI ~22.0
	outNorm := RenderTemplate(blocks, map[string]any{"weight": "70", "height": "178"})
	if !strings.Contains(outNorm, "ИМТ в пределах нормы.") {
		t.Errorf("expected normal BMI snippet, got %q", outNorm)
	}
	if strings.Contains(outNorm, "Избыточная") || strings.Contains(outNorm, "Дефицит") {
		t.Errorf("unexpected overweight/underweight snippet in %q", outNorm)
	}

	// Exact 25.0 (100 kg / 2.00 m^2)
	outExact := RenderTemplate(blocks, map[string]any{"weight": "100", "height": "200"})
	if !strings.Contains(outExact, "Избыточная масса тела.") || !strings.Contains(outExact, "(ровно 25)") {
		t.Errorf("expected >= 25 and == 25 snippets, got %q", outExact)
	}

	// Underweight ~15.4
	outUnder := RenderTemplate(blocks, map[string]any{"weight": "50", "height": "180"})
	if !strings.Contains(outUnder, "Дефицит массы тела.") {
		t.Errorf("expected underweight snippet, got %q", outUnder)
	}
}

func TestDetectCyclicDependencies(t *testing.T) {
	// Cyclic: calc_1 depends on inp_1, inp_1 has show_if on calc_1
	cyclic := []Block{
		{
			ID:     "inp_1",
			Type:   "input",
			ShowIf: &ShowIf{FieldID: "calc_1", Operator: "gt", Equals: 5},
		},
		{
			ID:      "calc_1",
			Type:    "calc",
			Formula: "inp_1 * 2",
		},
	}
	hasCycle, cycle := DetectCyclicDependencies(cyclic)
	if !hasCycle || len(cycle) < 2 {
		t.Fatalf("expected cycle to be detected, got hasCycle=%v cycle=%v", hasCycle, cycle)
	}

	// EvaluateTemplateContext must still terminate safely even if given cyclic blocks
	_ = EvaluateTemplateContext(cyclic, map[string]any{"inp_1": "10"})

	// Non-cyclic: inp_1 -> calc_1 -> snip_1
	acyclic := []Block{
		{ID: "inp_1", Type: "input"},
		{ID: "calc_1", Type: "calc", Formula: "inp_1 * 2"},
		{ID: "snip_1", Type: "text", Content: "High", ShowIf: &ShowIf{FieldID: "calc_1", Operator: "gt", Equals: 10}},
	}
	hasCycle2, _ := DetectCyclicDependencies(acyclic)
	if hasCycle2 {
		t.Fatalf("expected no cycle for acyclic blocks")
	}
}

func TestStorageCacheConsistency(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStorage(dir)
	if err != nil {
		t.Fatalf("NewStorage failed: %v", err)
	}

	// Populate cache on empty storage
	folders, err := st.LoadFolders()
	if err != nil || len(folders) != 0 {
		t.Fatalf("expected 0 folders, got %d (err=%v)", len(folders), err)
	}
	templates, err := st.LoadTemplates()
	if err != nil || len(templates) != 0 {
		t.Fatalf("expected 0 templates, got %d (err=%v)", len(templates), err)
	}

	// SaveFolder invalidates folder cache
	if err := st.SaveFolders([]Folder{{ID: "f1", Name: "Test Folder", Enabled: true}}); err != nil {
		t.Fatalf("SaveFolders failed: %v", err)
	}
	folders, err = st.LoadFolders()
	if err != nil || len(folders) != 1 || folders[0].Name != "Test Folder" {
		t.Fatalf("expected cached folders to update after SaveFolders, got %+v (err=%v)", folders, err)
	}
	// Mutating returned slice must not corrupt cache
	folders[0].Name = "Mutated"
	folders2, _ := st.LoadFolders()
	if folders2[0].Name != "Test Folder" {
		t.Fatalf("expected cache isolation from caller mutations, got %q", folders2[0].Name)
	}

	// SaveTemplate invalidates template cache
	saved, err := st.SaveTemplate(&Template{ID: "t1", Title: "Alpha", Trigger: "/alpha", Blocks: []Block{{ID: "b1", Type: "text", Content: "Hello"}}})
	if err != nil {
		t.Fatalf("SaveTemplate failed: %v", err)
	}
	templates, err = st.LoadTemplates()
	if err != nil || len(templates) != 1 || templates[0].Title != "Alpha" {
		t.Fatalf("expected 1 template after SaveTemplate, got %+v (err=%v)", templates, err)
	}

	// Soft delete + Restore invalidates template cache
	if err := st.DeleteTemplate(saved.ID, true); err != nil {
		t.Fatalf("DeleteTemplate(soft) failed: %v", err)
	}
	templates, _ = st.LoadTemplates()
	if len(templates) != 0 {
		t.Fatalf("expected 0 templates after soft delete, got %d", len(templates))
	}
	if err := st.RestoreTemplate(saved.ID); err != nil {
		t.Fatalf("RestoreTemplate failed: %v", err)
	}
	templates, _ = st.LoadTemplates()
	if len(templates) != 1 || templates[0].ID != saved.ID {
		t.Fatalf("expected restored template in cache, got %+v", templates)
	}
}

func strPtr(s string) *string { return &s }
