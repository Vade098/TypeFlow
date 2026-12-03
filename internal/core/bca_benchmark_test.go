package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func getFixturePath(t *testing.T, filename string) string {
	candidates := []string{
		filepath.Join("..", "..", "tests", "fixtures", filename),
		filepath.Join("tests", "fixtures", filename),
		filepath.Join("C:\\Users\\User\\Desktop\\TypeFlow\\tests\\fixtures", filename),
		filepath.Join("C:\\Users\\User\\Desktop", filename),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatalf("Fixture file not found: %s", filename)
	return ""
}

func readBenchmarkText(t *testing.T, filename string) string {
	path := getFixturePath(t, filename)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Failed to read fixture file %s: %v", path, err)
	}
	// Universal newline normalization matching Python open(..., "r")
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func loadBCATemplate(t *testing.T) *Template {
	bcaPath := getFixturePath(t, "бца.txt")
	title := "КТ-ангиография БЦА"
	trigger := "бца"
	tpl, err := ImportPhraseExpressFile(bcaPath, &title, &trigger, nil, nil, nil)
	if err != nil {
		t.Fatalf("Failed to import BCA file %s: %v", bcaPath, err)
	}
	return tpl
}

func diffStrings(rendered, expected string) string {
	if rendered == expected {
		return ""
	}

	rRunes := []rune(rendered)
	eRunes := []rune(expected)

	minLen := len(rRunes)
	if len(eRunes) < minLen {
		minLen = len(eRunes)
	}

	diffIdx := -1
	for i := 0; i < minLen; i++ {
		if rRunes[i] != eRunes[i] {
			diffIdx = i
			break
		}
	}
	if diffIdx == -1 {
		diffIdx = minLen
	}

	line := 1
	col := 1
	for i := 0; i < diffIdx && i < len(rRunes); i++ {
		if rRunes[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}

	start := diffIdx - 30
	if start < 0 {
		start = 0
	}
	endR := diffIdx + 30
	if endR > len(rRunes) {
		endR = len(rRunes)
	}
	endE := diffIdx + 30
	if endE > len(eRunes) {
		endE = len(eRunes)
	}

	var rChar, eChar string
	if diffIdx < len(rRunes) {
		rChar = fmt.Sprintf("%q (U+%04X)", rRunes[diffIdx], rRunes[diffIdx])
	} else {
		rChar = "<EOF>"
	}
	if diffIdx < len(eRunes) {
		eChar = fmt.Sprintf("%q (U+%04X)", eRunes[diffIdx], eRunes[diffIdx])
	} else {
		eChar = "<EOF>"
	}

	return fmt.Sprintf(
		"Difference at index %d (line %d, col %d):\n"+
			"Rendered: len=%d, char at diff=%s, context=%q\n"+
			"Expected: len=%d, char at diff=%s, context=%q",
		diffIdx, line, col,
		len(rRunes), rChar, string(rRunes[start:endR]),
		len(eRunes), eChar, string(eRunes[start:endE]),
	)
}

func TestBCATemplateStructure(t *testing.T) {
	bcaTemplate := loadBCATemplate(t)

	if bcaTemplate.Title != "КТ-ангиография БЦА" {
		t.Errorf("Title got %q, want 'КТ-ангиография БЦА'", bcaTemplate.Title)
	}
	if bcaTemplate.Trigger != "бца" {
		t.Errorf("Trigger got %q, want 'бца'", bcaTemplate.Trigger)
	}
	if len(bcaTemplate.Blocks) != 58 {
		t.Fatalf("Blocks count got %d, want 58", len(bcaTemplate.Blocks))
	}

	// Block types distribution
	counts := make(map[string]int)
	for _, b := range bcaTemplate.Blocks {
		counts[b.Type]++
	}

	expectedCounts := map[string]int{
		"text":            17,
		"date":            1,
		"input":           5,
		"radio":           32,
		"matrix_checkbox": 1,
		"matrix_radio":    2,
	}
	for typ, expected := range expectedCounts {
		if counts[typ] != expected {
			t.Errorf("Block type %s count got %d, want %d", typ, counts[typ], expected)
		}
	}

	// Check date block
	var dateBlocks []Block
	for _, b := range bcaTemplate.Blocks {
		if b.Type == "date" {
			dateBlocks = append(dateBlocks, b)
		}
	}
	if len(dateBlocks) != 1 {
		t.Fatalf("date blocks count got %d, want 1", len(dateBlocks))
	}
	if dateBlocks[0].Format != "%d.%m.%Y" {
		t.Errorf("date block format got %q, want '%%d.%%m.%%Y'", dateBlocks[0].Format)
	}

	// Check study time auto_time_format and required
	var timeBlock *Block
	for i := range bcaTemplate.Blocks {
		if bcaTemplate.Blocks[i].ID == "Study time" {
			timeBlock = &bcaTemplate.Blocks[i]
			break
		}
	}
	if timeBlock == nil {
		t.Fatalf("Study time block not found")
	}
	if timeBlock.Type != "input" {
		t.Errorf("Study time type got %s, want input", timeBlock.Type)
	}
	if !timeBlock.AutoTimeFormat {
		t.Errorf("Study time auto_time_format got false, want true")
	}
	if !timeBlock.Required {
		t.Errorf("Study time required got false, want true")
	}

	// Check matrix checkbox block
	var osaBlock *Block
	for i := range bcaTemplate.Blocks {
		if bcaTemplate.Blocks[i].ID == "ОБЩИЕ СОННЫЕ АРТЕРИИ" {
			osaBlock = &bcaTemplate.Blocks[i]
			break
		}
	}
	if osaBlock == nil {
		t.Fatalf("ОБЩИЕ СОННЫЕ АРТЕРИИ block not found")
	}
	if osaBlock.Type != "matrix_checkbox" {
		t.Errorf("ОБЩИЕ СОННЫЕ АРТЕРИИ type got %s, want matrix_checkbox", osaBlock.Type)
	}
	hasPOSA, hasLOSA := false, false
	for _, r := range osaBlock.Rows {
		if r == "П ОСА" {
			hasPOSA = true
		}
		if r == "Л ОСА" {
			hasLOSA = true
		}
	}
	if !hasPOSA || !hasLOSA {
		t.Errorf("ОБЩИЕ СОННЫЕ АРТЕРИИ missing П ОСА or Л ОСА rows: %v", osaBlock.Rows)
	}
	revMap, ok := osaBlock.RowEmptyVals.(map[string]string)
	if !ok || revMap["П ОСА"] != "ПРАВАЯ ОСА: без особенностей" {
		t.Errorf("RowEmptyVals mismatch: %+v", osaBlock.RowEmptyVals)
	}
	if osaBlock.RowEnum != "\n" {
		t.Errorf("RowEnum got %q, want '\\n'", osaBlock.RowEnum)
	}

	// Check matrix radio block
	var kinkingBlock *Block
	for i := range bcaTemplate.Blocks {
		if bcaTemplate.Blocks[i].ID == "Какие извитости справа?" {
			kinkingBlock = &bcaTemplate.Blocks[i]
			break
		}
	}
	if kinkingBlock == nil {
		t.Fatalf("Какие извитости справа? block not found")
	}
	if kinkingBlock.Type != "matrix_radio" {
		t.Errorf("Какие извитости справа? type got %s, want matrix_radio", kinkingBlock.Type)
	}
	if kinkingBlock.ShowIf == nil || kinkingBlock.ShowIf.FieldID != "Есть извитости правой ВСА?" || kinkingBlock.ShowIf.Equals != "да, извитости есть справа" {
		t.Errorf("kinkingBlock ShowIf got %+v", kinkingBlock.ShowIf)
	}
}

func TestBCAVisgroupsHiddenByDefault(t *testing.T) {
	bcaTemplate := loadBCATemplate(t)

	var conditionalBlocks []Block
	for _, b := range bcaTemplate.Blocks {
		if b.ShowIf != nil {
			conditionalBlocks = append(conditionalBlocks, b)
		}
	}

	if len(conditionalBlocks) != 23 {
		t.Fatalf("Conditional blocks count got %d, want 23", len(conditionalBlocks))
	}

	// Default values dictionary
	defaultValues := make(map[string]any)
	for _, b := range bcaTemplate.Blocks {
		if b.Type == "radio" || b.Type == "input" {
			defaultValues[b.ID] = b.Default
		}
	}

	// Every conditional block MUST be hidden under default values
	for _, b := range conditionalBlocks {
		if CheckCondition(b, defaultValues) {
			t.Errorf("Block %q should be hidden by default!", b.Label)
		}
	}

	// Verify conditional appearance on selection
	var stenosisBlock *Block
	for i := range bcaTemplate.Blocks {
		if bcaTemplate.Blocks[i].ID == "Выраженность стеноза правой ПклА" {
			stenosisBlock = &bcaTemplate.Blocks[i]
			break
		}
	}
	if stenosisBlock == nil {
		t.Fatalf("Выраженность стеноза правой ПклА block not found")
	}

	if CheckCondition(*stenosisBlock, defaultValues) {
		t.Errorf("stenosisBlock should be hidden under default values")
	}

	// Trigger condition
	defaultValues["Правая ПклА изменена?"] = "правая ПклА стенозирована"
	if !CheckCondition(*stenosisBlock, defaultValues) {
		t.Errorf("stenosisBlock should be visible when parent set to 'правая ПклА стенозирована'")
	}
}

func TestBCABenchmark1ExactMatch(t *testing.T) {
	bcaTemplate := loadBCATemplate(t)
	expectedText := readBenchmarkText(t, "1 - норма.txt")

	values := map[string]any{
		"Date":       "17.11.2026",
		"Study time": "13:31",
		"Dose":       "3,13",
		"Volume":     "60",
	}

	rendered := RenderTemplate(bcaTemplate.Blocks, values)
	if rendered != expectedText {
		diff := diffStrings(rendered, expectedText)
		t.Fatalf("Benchmark 1 (Норма) output does not match word-for-word!\n%s", diff)
	}
}

func TestBCABenchmark2ExactMatch(t *testing.T) {
	bcaTemplate := loadBCATemplate(t)
	expectedText := readBenchmarkText(t, "2 - вариант патологии.txt")

	values := map[string]any{
		"Date":                         "17.11.2026",
		"Study time":                   "1431", // auto_time_format converts 1431 to 14:31
		"Dose":                         "3,13",
		"Volume":                       "60",
		"Дуга аорты изменена?":         "атеросклероз",
		"Правая ПклА изменена?":        "без значимого стеноза",
		"Левая ПклА изменена?":         "без значимого стеноза",
		"Правая ПА изменена?":          "правая ПА аплазирована",
		"Уровень аплазии правой ПА":    "на всем протяжении",
		"Левая ПА изменена?":           "левая ПА аплазирована",
		"Уровень аплазии левой ПА":     "на уровне V4-сегмента",
		"Базилярная артерия изменена?": "фузиформная",
		"ОБЩИЕ СОННЫЕ АРТЕРИИ": map[string]any{
			"П ОСА": []string{"б/стеноза"},
			"Л ОСА": []string{"б/стеноза"},
		},
		"Есть стеноз правой ВСА?":    "справа есть АСБ, нет стеноза",
		"Есть извитости правой ВСА?": "да, извитости есть справа",
		"Какие извитости справа?": map[string]any{
			"С-образная": "с кинкингом",
		},
		"Есть стеноз левой ВСА?":        "слева есть АСБ, есть стеноз",
		"Уровень стеноза NASCET слева?": "в луковице",
		"Дописывает % NASCET слева":     "25% (NASCET); ",
		"Есть извитости левой ВСА?":     "да, извитости есть слева",
		"Какие извитости слева?": map[string]any{
			"S-образная": "с кинкингами",
		},
		"Виллизиев круг":  "гипоплазия",
		"Окклюзия":        "окклюзия М1 слева",
		"Аневризмы и АВМ": "аневризма",
	}

	rendered := RenderTemplate(bcaTemplate.Blocks, values)
	if rendered != expectedText {
		diff := diffStrings(rendered, expectedText)
		t.Fatalf("Benchmark 2 (Патология 1) output does not match word-for-word!\n%s", diff)
	}
}

func TestBCABenchmark3ExactMatch(t *testing.T) {
	bcaTemplate := loadBCATemplate(t)
	expectedText := readBenchmarkText(t, "3 - вариант патологии.txt")

	values := map[string]any{
		"Date":                             "17.11.2026",
		"Study time":                       "14:51",
		"Dose":                             "3,13",
		"Volume":                           "60",
		"Дуга аорты изменена?":             "атеросклероз",
		"Правая ПклА изменена?":            "правая ПклА стенозирована",
		"Выраженность стеноза правой ПклА": "70%",
		"Левая ПклА изменена?":             "левая ПклА стенозирована",
		"Выраженность стеноза левой ПклА":  "окклюзия",
		"Правая ПА изменена?":              "правая ПА окклюзирована",
		"Уровень окклюзии правой ПА":       "на уровне V3-сегмента",
		"Левая ПА изменена?":               "левая ПА субокклюзирована",
		"Уровень субокклюзии левой ПА":     "на уровне V4-сегмента",
		"Базилярная артерия изменена?":     "фенестрация",
		"ОБЩИЕ СОННЫЕ АРТЕРИИ": map[string]any{
			"П ОСА": []string{"сред 50%"},
			"Л ОСА": []string{"верх 30% "},
		},
		"Есть стеноз правой ВСА?":    "справа окклюзия",
		"Уровень окклюзии справа?":   "субкраниально",
		"Есть извитости правой ВСА?": "да, извитости есть справа",
		"Какие извитости справа?": map[string]any{
			"С-образная": "без перегибов; ",
		},
		"Есть стеноз левой ВСА?":        "слева есть АСБ, есть стеноз",
		"Уровень стеноза NASCET слева?": "в луковице",
		"Дописывает % NASCET слева":     "45% (NASCET); ",
		"Есть извитости левой ВСА?":     "да, извитости есть слева",
		"Какие извитости слева?": map[string]any{
			"С-образная": "с кинкингами",
		},
		"Виллизиев круг":  "гипоплазия",
		"Окклюзия":        "окклюзия М2 слева",
		"Аневризмы и АВМ": "АВМ",
	}

	rendered := RenderTemplate(bcaTemplate.Blocks, values)
	if rendered != expectedText {
		diff := diffStrings(rendered, expectedText)
		t.Fatalf("Benchmark 3 (Патология 2) output does not match word-for-word!\n%s", diff)
	}
}
