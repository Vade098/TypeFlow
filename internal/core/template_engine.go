package core

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PresetVariables maps calc preset names to the variables they reference.
var PresetVariables = map[string][]string{
	"ellipsoid_cm": {"a", "b", "c"},
	"ellipsoid_mm": {"a", "b", "c"},
	"nascet":       {"d_stenosis", "d_normal"},
	"bmi":          {"weight", "height"},
	"adrenal_apw":  {"enhanced", "delayed", "unenhanced"},
	"adrenal_rpw":  {"enhanced", "delayed"},
	"recist":       {"lesions"},
}

var varRegex = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)
var wordRegex = regexp.MustCompile(`\{?([a-zA-Z0-9_]+)\}?`)

// ExtractFormulaVariables extracts all variable names referenced in a formula.
func ExtractFormulaVariables(formula string) []string {
	if formula == "" {
		return nil
	}
	matches := wordRegex.FindAllStringSubmatch(formula, -1)
	var vars []string
	seen := make(map[string]bool)
	reserved := map[string]bool{
		"round": true, "min": true, "max": true, "abs": true, "sqrt": true, "pi": true,
	}
	for _, m := range matches {
		if len(m) > 1 {
			v := m[1]
			// exclude pure digits and reserved math functions
			if _, err := strconv.Atoi(v); err != nil && !reserved[strings.ToLower(v)] {
				if !seen[v] {
					seen[v] = true
					vars = append(vars, v)
				}
			}
		}
	}
	return vars
}

// NormalizeDateFormat converts date formats like dd.mm.yyyy or %d.%m.%Y to Go format 02.01.2006.
func NormalizeDateFormat(fmtStr string) string {
	if fmtStr == "" {
		return "02.01.2006"
	}

	res := fmtStr

	// If format uses strftime % syntax
	if strings.Contains(res, "%") {
		replacements := []struct {
			pat string
			rep string
		}{
			{"%Y", "2006"},
			{"%y", "06"},
			{"%m", "01"},
			{"%d", "02"},
			{"%H", "15"},
			{"%M", "04"},
			{"%S", "05"},
		}
		for _, r := range replacements {
			res = strings.ReplaceAll(res, r.pat, r.rep)
		}
		return res
	}

	// Human-friendly formats (dd.mm.yyyy, yyyy-mm-dd HH:MM)
	replacements := []struct {
		pat string
		rep string
	}{
		{"yyyy", "2006"},
		{"YYYY", "2006"},
		{"yy", "06"},
		{"YY", "06"},
		{"dd", "02"},
		{"DD", "02"},
		{"HH", "15"},
		{"hh", "15"},
		{"MM", "04"}, // minutes
		{"mm", "01"}, // month
		{"ss", "05"},
		{"SS", "05"},
	}
	for _, r := range replacements {
		res = strings.ReplaceAll(res, r.pat, r.rep)
	}
	return res
}

// FormatAutoTime converts "1331", "13 31", "930", "9 30" -> "13:31", "09:30". Leaves existing "13:31" as-is.
func FormatAutoTime(val string) string {
	s := strings.TrimSpace(val)
	if strings.Contains(s, " ") && !strings.Contains(s, ":") {
		parts := strings.Fields(s)
		if len(parts) == 2 {
			h, err1 := strconv.Atoi(parts[0])
			m, err2 := strconv.Atoi(parts[1])
			if err1 == nil && err2 == nil {
				return fmt.Sprintf("%02d:%02d", h, m)
			}
		}
	}
	var digits []rune
	for _, r := range s {
		if unicodeIsDigit(r) {
			digits = append(digits, r)
		}
	}
	if len(digits) == 4 {
		return string(digits[:2]) + ":" + string(digits[2:])
	} else if len(digits) == 3 {
		return "0" + string(digits[:1]) + ":" + string(digits[1:])
	}
	return val
}

func unicodeIsDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// resolveNumericCandidate extracts a numeric value for fieldID from values,
// preferring derived _raw and _num keys (used by calc and radio blocks).
func resolveNumericCandidate(fieldID string, values map[string]any) (float64, bool) {
	keys := []string{
		fieldID + "_raw",
		fieldID + "_num",
		fieldID,
		fieldID + "_label",
		fieldID + "_selected",
	}
	for _, k := range keys {
		v, ok := values[k]
		if !ok || v == nil {
			continue
		}
		switch nv := v.(type) {
		case float64:
			if !math.IsNaN(nv) && !math.IsInf(nv, 0) {
				return nv, true
			}
		case float32:
			f := float64(nv)
			if !math.IsNaN(f) && !math.IsInf(f, 0) {
				return f, true
			}
		case int:
			return float64(nv), true
		case int64:
			return float64(nv), true
		default:
			if f, ok := parseFlexibleFloat(fmt.Sprint(v)); ok {
				return f, true
			}
		}
	}
	return 0, false
}

// CheckCondition checks if a block's conditional visibility rule (show_if) is satisfied.
func CheckCondition(block Block, values map[string]any) bool {
	showIf := block.ShowIf
	if showIf == nil {
		return true
	}
	fieldID := showIf.FieldID
	if fieldID == "" {
		return true
	}

	op := strings.ToLower(strings.TrimSpace(showIf.Operator))
	switch op {
	case "range":
		num, ok := resolveNumericCandidate(fieldID, values)
		if !ok {
			return false
		}
		if showIf.Min == nil && showIf.Max == nil {
			return false
		}
		minVal := -math.MaxFloat64
		maxVal := math.MaxFloat64
		if showIf.Min != nil {
			minVal = *showIf.Min
		}
		if showIf.Max != nil {
			maxVal = *showIf.Max
		}
		if minVal > maxVal {
			minVal, maxVal = maxVal, minVal
		}
		return num >= minVal && num <= maxVal

	case "eq", "gt", "lt", "gte", "lte":
		num, ok := resolveNumericCandidate(fieldID, values)
		if !ok {
			return false
		}
		var target float64
		var hasTarget bool
		if showIf.Equals != nil {
			target, hasTarget = parseFlexibleFloat(fmt.Sprint(showIf.Equals))
		} else if showIf.Min != nil {
			target = *showIf.Min
			hasTarget = true
		}
		if !hasTarget {
			return false
		}
		switch op {
		case "eq":
			return math.Abs(num-target) < 1e-9
		case "gt":
			return num > target
		case "lt":
			return num < target
		case "gte":
			return num >= target
		case "lte":
			return num <= target
		}
	}

	actual, exists := values[fieldID]
	_, hasRaw := values[fieldID+"_raw"]
	if !exists && !hasRaw {
		return false
	}

	var candidates []any
	if exists {
		candidates = append(candidates, actual)
	}
	if rawVal, ok := values[fieldID+"_raw"]; ok && rawVal != nil {
		candidates = append(candidates, rawVal)
	}
	if numVal, ok := values[fieldID+"_num"]; ok && numVal != nil {
		candidates = append(candidates, numVal)
	}
	if labelVal, ok := values[fieldID+"_label"]; ok && labelVal != nil && labelVal != actual {
		candidates = append(candidates, labelVal)
	}
	if selVal, ok := values[fieldID+"_selected"]; ok && selVal != nil && selVal != actual {
		candidates = append(candidates, selVal)
	}

	expected := showIf.Equals

	// Boolean matching
	if expBool, ok := expected.(bool); ok {
		for _, cand := range candidates {
			var candBool bool
			switch cv := cand.(type) {
			case bool:
				candBool = cv
			case string:
				s := strings.ToLower(strings.TrimSpace(cv))
				candBool = (s == "true" || s == "1" || s == "yes" || s == "да")
			default:
				candBool = cand != nil && cand != 0
			}
			if candBool == expBool {
				return true
			}
		}
		return false
	}

	// Slice / list matching
	switch expList := expected.(type) {
	case []string:
		for _, cand := range candidates {
			candStr := strings.TrimSpace(fmt.Sprint(cand))
			for _, item := range expList {
				if candStr == strings.TrimSpace(item) {
					return true
				}
			}
		}
		return false
	case []any:
		for _, cand := range candidates {
			candStr := strings.TrimSpace(fmt.Sprint(cand))
			for _, item := range expList {
				if candStr == strings.TrimSpace(fmt.Sprint(item)) {
					return true
				}
			}
		}
		return false
	}

	// Numeric matching
	if expNum, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(expected)), 64); err == nil {
		for _, cand := range candidates {
			if candNum, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(cand)), 64); err == nil {
				if candNum == expNum {
					return true
				}
			}
		}
	}

	// Exact or string matching
	expStr := strings.TrimSpace(fmt.Sprint(expected))
	for _, cand := range candidates {
		if strings.TrimSpace(fmt.Sprint(cand)) == expStr {
			return true
		}
	}

	return false
}

func normalizeMatrixSelections(rows []string, selectedData any) map[string][]string {
	selectedDict := make(map[string][]string)

	switch data := selectedData.(type) {
	case map[string]any:
		for r, cVal := range data {
			switch cv := cVal.(type) {
			case []string:
				selectedDict[r] = cv
			case []any:
				var list []string
				for _, x := range cv {
					list = append(list, fmt.Sprint(x))
				}
				selectedDict[r] = list
			case string:
				if cv != "" {
					selectedDict[r] = []string{cv}
				} else {
					selectedDict[r] = []string{}
				}
			default:
				if cv != nil {
					s := fmt.Sprint(cv)
					if s != "" {
						selectedDict[r] = []string{s}
					}
				}
			}
		}
	case map[string][]string:
		for r, cv := range data {
			selectedDict[r] = cv
		}
	case map[string]string:
		for r, cv := range data {
			if cv != "" {
				selectedDict[r] = []string{cv}
			}
		}
	case []any:
		for idx, cVal := range data {
			if idx < len(rows) {
				rName := rows[idx]
				switch cv := cVal.(type) {
				case []string:
					selectedDict[rName] = cv
				case []any:
					var list []string
					for _, x := range cv {
						list = append(list, fmt.Sprint(x))
					}
					selectedDict[rName] = list
				case string:
					if cv != "" {
						selectedDict[rName] = []string{cv}
					}
				}
			}
		}
	case [][]string:
		for idx, list := range data {
			if idx < len(rows) {
				selectedDict[rows[idx]] = list
			}
		}
	}

	return selectedDict
}

func lookupMatrixCellText(block Block, rIdx int, row, col string) string {
	textVal := ""
	cols := block.Cols
	vals := block.Vals

	switch v := vals.(type) {
	case map[string]map[string]string:
		if rowMap, ok := v[row]; ok {
			if val, ok := rowMap[col]; ok {
				textVal = val
			} else if val, ok := rowMap[strings.TrimSpace(col)]; ok {
				textVal = val
			}
		}
	case map[string]any:
		if rowVal, ok := v[row]; ok {
			if rowMap, ok := rowVal.(map[string]any); ok {
				if val, ok := rowMap[col]; ok {
					textVal = fmt.Sprint(val)
				} else if val, ok := rowMap[strings.TrimSpace(col)]; ok {
					textVal = fmt.Sprint(val)
				}
			} else if rowMap, ok := rowVal.(map[string]string); ok {
				if val, ok := rowMap[col]; ok {
					textVal = val
				} else if val, ok := rowMap[strings.TrimSpace(col)]; ok {
					textVal = val
				}
			}
		} else if val, ok := v[col]; ok {
			textVal = fmt.Sprint(val)
		} else if val, ok := v[strings.TrimSpace(col)]; ok {
			textVal = fmt.Sprint(val)
		}
	case map[string]string:
		if val, ok := v[col]; ok {
			textVal = val
		} else if val, ok := v[strings.TrimSpace(col)]; ok {
			textVal = val
		}
	case [][]string:
		if rIdx < len(v) {
			cIdx := -1
			for i, c := range cols {
				if c == col {
					cIdx = i
					break
				}
			}
			if cIdx >= 0 && cIdx < len(v[rIdx]) {
				textVal = v[rIdx][cIdx]
			}
		}
	case []any:
		if rIdx < len(v) {
			if rowSlice, ok := v[rIdx].([]any); ok {
				cIdx := -1
				for i, c := range cols {
					if c == col {
						cIdx = i
						break
					}
				}
				if cIdx >= 0 && cIdx < len(rowSlice) {
					textVal = fmt.Sprint(rowSlice[cIdx])
				}
			} else if rowSlice, ok := v[rIdx].([]string); ok {
				cIdx := -1
				for i, c := range cols {
					if c == col {
						cIdx = i
						break
					}
				}
				if cIdx >= 0 && cIdx < len(rowSlice) {
					textVal = rowSlice[cIdx]
				}
			}
		}
	}

	if textVal == "" {
		textVal = col
	}
	return textVal
}

func parseFlexibleFloat(s string) (float64, bool) {
	cleaned := strings.TrimSpace(s)
	if cleaned == "" {
		return 0, false
	}
	cleaned = strings.ReplaceAll(cleaned, ",", ".")
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func computeMatrixMetrics(block Block, selectedData any) (totalCount int, rowsCount int, sum float64, colCounts []int) {
	colCounts = make([]int, len(block.Cols))
	selectedDict := normalizeMatrixSelections(block.Rows, selectedData)

	for rIdx, row := range block.Rows {
		selectedCols := selectedDict[row]
		if len(selectedCols) == 0 {
			continue
		}
		rowsCount++
		for _, col := range selectedCols {
			totalCount++
			trimmedCol := strings.TrimSpace(col)
			for cIdx, cName := range block.Cols {
				if cName == col || strings.TrimSpace(cName) == trimmedCol {
					colCounts[cIdx]++
					break
				}
			}
			cellText := lookupMatrixCellText(block, rIdx, row, col)
			if f, ok := parseFlexibleFloat(cellText); ok {
				sum += f
			} else if f, ok := parseFlexibleFloat(col); ok {
				sum += f
			}
		}
	}
	return totalCount, rowsCount, sum, colCounts
}

// RenderMatrixBlock renders matrix_checkbox or matrix_radio block output.
func RenderMatrixBlock(block Block, selectedData any) string {
	rows := block.Rows
	rowEmptyVals := block.RowEmptyVals

	enumSep := block.Enum
	if enumSep == "" {
		enumSep = ", "
	}
	lastEnumSep := block.LastEnum
	if lastEnumSep == "" {
		lastEnumSep = ", "
	}
	rowEnumSep := block.RowEnum
	if rowEnumSep == "" {
		rowEnumSep = ";\n"
	}
	rowFormat := block.GetRowFormat()

	selectedDict := normalizeMatrixSelections(rows, selectedData)

	var rowLines []string

	for rIdx, row := range rows {
		selectedCols := selectedDict[row]

		if len(selectedCols) > 0 {
			var colTexts []string
			for _, col := range selectedCols {
				colTexts = append(colTexts, lookupMatrixCellText(block, rIdx, row, col))
			}

			var joinedCols string
			if len(colTexts) > 1 && lastEnumSep != "" && lastEnumSep != enumSep {
				joinedCols = strings.Join(colTexts[:len(colTexts)-1], enumSep) + lastEnumSep + colTexts[len(colTexts)-1]
			} else {
				joinedCols = strings.Join(colTexts, enumSep)
			}

			line := joinedCols
			if rowFormat != "" {
				line = strings.ReplaceAll(rowFormat, "{row}", row)
				line = strings.ReplaceAll(line, "{values}", joinedCols)
			}
			rowLines = append(rowLines, line)
		} else {
			// Empty row value
			emptyText := ""
			switch rev := rowEmptyVals.(type) {
			case map[string]string:
				emptyText = rev[row]
			case map[string]any:
				if val, ok := rev[row]; ok && val != nil {
					emptyText = fmt.Sprint(val)
				}
			case string:
				emptyText = rev
			}

			if emptyText != "" {
				line := emptyText
				if rowFormat != "" && strings.Contains(rowFormat, "{values}") {
					line = strings.ReplaceAll(rowFormat, "{row}", row)
					line = strings.ReplaceAll(line, "{values}", emptyText)
				}
				rowLines = append(rowLines, line)
			}
		}
	}

	return strings.Join(rowLines, rowEnumSep)
}

// SubstituteVariables substitutes {var_name} placeholders in text using the context dictionary.
func SubstituteVariables(text string, context map[string]any) string {
	if text == "" {
		return ""
	}
	return varRegex.ReplaceAllStringFunc(text, func(m string) string {
		varName := m[1 : len(m)-1]
		if val, ok := context[varName]; ok {
			if val == nil {
				return ""
			}
			return fmt.Sprint(val)
		}
		return m
	})
}

func evaluateCalcBlock(b Block, ctx map[string]any) error {
	calcTarget := b.GetPreset()
	if calcTarget == "" {
		calcTarget = b.Formula
	}
	if strings.Contains(calcTarget, "{") {
		calcTarget = SubstituteVariables(calcTarget, ctx)
	}

	prec := b.Precision
	numResult, err := Calculate(calcTarget, ctx, nil)
	formattedNum := "0"
	if err == nil {
		if prec == 0 {
			formattedNum = fmt.Sprintf("%d", int(math.Round(numResult)))
		} else {
			formattedNum = fmt.Sprintf("%.*f", prec, numResult)
		}
	} else {
		numResult = 0.0
	}

	gradeText := ""
	if err == nil && len(b.GradeRules) > 0 {
		for _, rule := range b.GradeRules {
			if numResult >= rule.Min && numResult <= rule.Max {
				gradeText = rule.Text
				break
			}
		}
	}

	calcOutput := b.Prefix + formattedNum + b.Unit + b.Suffix
	if gradeText != "" {
		calcOutput = b.Prefix + formattedNum + b.Unit + " — " + gradeText + b.Suffix
	}
	if b.Format != "" && !b.HideInputs {
		fmtCtx := make(map[string]any, len(ctx)+3)
		for k, v := range ctx {
			fmtCtx[k] = v
		}
		fmtCtx["result"] = formattedNum + b.Unit
		fmtCtx["result_num"] = formattedNum
		fmtCtx["grade"] = gradeText
		calcOutput = b.Prefix + SubstituteVariables(b.Format, fmtCtx) + b.Suffix
	}
	ctx[b.ID] = calcOutput
	ctx[b.ID+"_grade"] = gradeText
	ctx[b.ID+"_num"] = formattedNum
	ctx[b.ID+"_formatted"] = calcOutput
	ctx[b.ID+"_raw"] = numResult
	return err
}

func setHiddenDerivedDefaults(b Block, ctx map[string]any) {
	ctx[b.ID] = ""
	switch b.Type {
	case "radio":
		ctx[b.ID+"_count"] = 0
		ctx[b.ID+"_num"] = 0.0
	case "matrix_checkbox", "matrix_radio":
		ctx[b.ID+"_count"] = 0
		ctx[b.ID+"_rows_count"] = 0
		ctx[b.ID+"_sum"] = 0.0
		for i := range b.Cols {
			ctx[fmt.Sprintf("%s_col_%d_count", b.ID, i+1)] = 0
		}
	case "calc":
		ctx[b.ID+"_num"] = "0"
		ctx[b.ID+"_formatted"] = ""
		ctx[b.ID+"_raw"] = 0.0
	}
}

// buildBlockDependencies returns a map of blockID -> list of blockIDs it depends on
// (via show_if or calc formula/preset variables that match existing block IDs).
func buildBlockDependencies(blocks []Block) map[string][]string {
	blockSet := make(map[string]bool, len(blocks))
	for _, b := range blocks {
		if b.ID != "" {
			blockSet[b.ID] = true
		}
	}

	deps := make(map[string][]string, len(blocks))
	for _, b := range blocks {
		if b.ID == "" {
			continue
		}
		seen := make(map[string]bool)
		addDep := func(depID string) {
			if depID != "" && depID != b.ID && blockSet[depID] && !seen[depID] {
				seen[depID] = true
				deps[b.ID] = append(deps[b.ID], depID)
			}
		}

		if b.ShowIf != nil && b.ShowIf.FieldID != "" {
			addDep(b.ShowIf.FieldID)
		}

		if b.Type == "calc" {
			preset := b.GetPreset()
			if preset != "" {
				if vars, ok := PresetVariables[preset]; ok {
					for _, v := range vars {
						addDep(v)
					}
				}
			}
			if b.Formula != "" {
				for _, v := range ExtractFormulaVariables(b.Formula) {
					base := strings.TrimSuffix(strings.TrimSuffix(v, "_raw"), "_num")
					addDep(v)
					addDep(base)
				}
			}
		}
	}
	return deps
}

// DetectCyclicDependencies checks if the template blocks contain any dependency cycle
// (e.g. a calc block depends on an input whose show_if depends on that calc block).
func DetectCyclicDependencies(blocks []Block) (bool, []string) {
	deps := buildBlockDependencies(blocks)
	// state: 0 = unvisited, 1 = visiting, 2 = visited
	state := make(map[string]int, len(blocks))
	var path []string

	var dfs func(id string) (bool, []string)
	dfs = func(id string) (bool, []string) {
		state[id] = 1
		path = append(path, id)
		for _, dep := range deps[id] {
			if state[dep] == 1 {
				// Extract cycle slice
				for i, p := range path {
					if p == dep {
						cycle := make([]string, len(path[i:])+1)
						copy(cycle, path[i:])
						cycle[len(cycle)-1] = dep
						return true, cycle
					}
				}
				return true, []string{dep, id}
			}
			if state[dep] == 0 {
				if found, cycle := dfs(dep); found {
					return true, cycle
				}
			}
		}
		path = path[:len(path)-1]
		state[id] = 2
		return false, nil
	}

	for _, b := range blocks {
		if b.ID != "" && state[b.ID] == 0 {
			if found, cycle := dfs(b.ID); found {
				return true, cycle
			}
		}
	}
	return false, nil
}

func evaluateNonCalcBlock(b Block, ctx map[string]any) {
	if !CheckCondition(b, ctx) {
		setHiddenDerivedDefaults(b, ctx)
		return
	}

	switch b.Type {
	case "date":
		normFmt := NormalizeDateFormat(b.Format)
		rawDate, hasDate := ctx[b.ID]
		renderedDate := ""
		if !hasDate || rawDate == nil || fmt.Sprint(rawDate) == "" {
			renderedDate = time.Now().Format(normFmt)
		} else {
			renderedDate = fmt.Sprint(rawDate)
		}

		formattedVal := ""
		if renderedDate != "" {
			formattedVal = b.Prefix + renderedDate + b.Suffix
		}
		ctx[b.ID] = renderedDate
		ctx[b.ID+"_formatted"] = formattedVal

	case "input":
		rawVal := ""
		if v, ok := ctx[b.ID]; ok && v != nil {
			rawVal = fmt.Sprint(v)
		} else if b.Default != nil {
			rawVal = fmt.Sprint(b.Default)
		}
		rawVal = strings.TrimRight(rawVal, "\r\n")
		if b.AutoTimeFormat && rawVal != "" {
			rawVal = FormatAutoTime(strings.TrimSpace(rawVal))
		}

		formattedVal := ""
		if rawVal != "" {
			formattedVal = b.Prefix + rawVal + b.Suffix
		}
		ctx[b.ID] = rawVal
		ctx[b.ID+"_formatted"] = formattedVal

	case "radio":
		rawVal := ""
		if v, ok := ctx[b.ID]; ok && v != nil {
			rawVal = fmt.Sprint(v)
		} else if b.Default != nil {
			rawVal = fmt.Sprint(b.Default)
		}

		outputVal := ""
		selectedLabel := ""
		matched := false
		for _, opt := range b.Options {
			optLabel := opt.Label
			optOut := opt.Output
			if rawVal == optLabel || (optOut != "" && rawVal == optOut) {
				outputVal = optOut
				selectedLabel = optLabel
				matched = true
				break
			}
		}
		if !matched && rawVal != "" {
			outputVal = rawVal
		}

		formattedVal := ""
		if outputVal != "" {
			formattedVal = b.Prefix + outputVal + b.Suffix
		}
		ctx[b.ID] = outputVal
		ctx[b.ID+"_formatted"] = formattedVal
		if selectedLabel != "" {
			ctx[b.ID+"_selected"] = selectedLabel
			ctx[b.ID+"_label"] = selectedLabel
		} else if rawVal != "" {
			ctx[b.ID+"_selected"] = rawVal
			ctx[b.ID+"_label"] = rawVal
		}

		if outputVal != "" {
			ctx[b.ID+"_count"] = 1
		} else {
			ctx[b.ID+"_count"] = 0
		}
		if f, ok := parseFlexibleFloat(outputVal); ok {
			ctx[b.ID+"_num"] = f
		} else if f, ok := parseFlexibleFloat(selectedLabel); ok {
			ctx[b.ID+"_num"] = f
		} else {
			ctx[b.ID+"_num"] = 0.0
		}

	case "matrix_checkbox", "matrix_radio":
		matrixData := ctx[b.ID]
		totalCount, rowsCount, sum, colCounts := computeMatrixMetrics(b, matrixData)
		matrixText := RenderMatrixBlock(b, matrixData)
		ctx[b.ID] = matrixText
		ctx[b.ID+"_count"] = totalCount
		ctx[b.ID+"_rows_count"] = rowsCount
		ctx[b.ID+"_sum"] = sum
		for i, cnt := range colCounts {
			ctx[fmt.Sprintf("%s_col_%d_count", b.ID, i+1)] = cnt
		}
	}
}

// EvaluateTemplateContext computes formatted and derived variables for all template blocks.
func EvaluateTemplateContext(blocks []Block, values map[string]any) map[string]any {
	ctx := make(map[string]any, len(values))
	for k, v := range values {
		ctx[k] = v
	}

	if len(blocks) == 0 {
		return ctx
	}

	deps := buildBlockDependencies(blocks)
	resolved := make([]bool, len(blocks))
	resolvedByID := make(map[string]bool, len(blocks))

	// Bounded multi-pass evaluation: resolves non-calc -> calc -> dependent non-calc/text
	// in topological order without ever risking an infinite loop on cyclic templates.
	maxPasses := len(blocks) + 1
	for pass := 0; pass < maxPasses; pass++ {
		progressed := false
		allResolved := true

		for i, b := range blocks {
			if resolved[i] {
				continue
			}

			// Wait until all parent/formula dependencies are resolved
			depsReady := true
			if b.ID != "" {
				for _, depID := range deps[b.ID] {
					if !resolvedByID[depID] {
						depsReady = false
						break
					}
				}
			}
			if !depsReady {
				allResolved = false
				continue
			}

			if b.Type == "calc" {
				if !CheckCondition(b, ctx) {
					setHiddenDerivedDefaults(b, ctx)
					resolved[i] = true
					if b.ID != "" {
						resolvedByID[b.ID] = true
					}
					progressed = true
				} else if err := evaluateCalcBlock(b, ctx); err == nil {
					resolved[i] = true
					if b.ID != "" {
						resolvedByID[b.ID] = true
					}
					progressed = true
				} else {
					allResolved = false
				}
			} else {
				evaluateNonCalcBlock(b, ctx)
				resolved[i] = true
				if b.ID != "" {
					resolvedByID[b.ID] = true
				}
				progressed = true
			}
		}

		if allResolved || !progressed {
			break
		}
	}

	// Fallback for any remaining unresolved blocks (e.g., broken/cyclic dependencies or div-by-zero)
	for i, b := range blocks {
		if resolved[i] {
			continue
		}
		if b.Type == "calc" {
			if !CheckCondition(b, ctx) {
				setHiddenDerivedDefaults(b, ctx)
			} else {
				_ = evaluateCalcBlock(b, ctx)
			}
		} else {
			evaluateNonCalcBlock(b, ctx)
		}
	}

	return ctx
}

// RenderTemplate renders template blocks into the final report string.
func RenderTemplate(blocks []Block, values map[string]any, separator ...string) string {
	// Detect variables referenced in text blocks or calc blocks to prevent duplicate output
	referencedVars := make(map[string]bool)
	for _, b := range blocks {
		if b.Type == "text" {
			matches := varRegex.FindAllStringSubmatch(b.Content, -1)
			for _, m := range matches {
				if len(m) > 1 {
					referencedVars[m[1]] = true
				}
			}
		} else if b.Type == "calc" {
			preset := b.GetPreset()
			if preset != "" {
				if vars, ok := PresetVariables[preset]; ok {
					for _, v := range vars {
						referencedVars[v] = true
					}
				}
			}
			if b.Formula != "" {
				for _, v := range ExtractFormulaVariables(b.Formula) {
					referencedVars[v] = true
				}
			}
		}
	}

	ctx := EvaluateTemplateContext(blocks, values)

	// Second pass: assemble final rendered parts
	var outputParts []string
	for _, b := range blocks {
		if !CheckCondition(b, ctx) {
			continue
		}

		if b.Type == "text" {
			renderedText := SubstituteVariables(b.Content, ctx)
			if renderedText != "" {
				outputParts = append(outputParts, renderedText)
			}
		} else {
			shouldEmit := true
			if b.Emit != nil {
				shouldEmit = *b.Emit
			} else {
				shouldEmit = !referencedVars[b.ID]
			}

			if shouldEmit {
				val := ""
				switch b.Type {
				case "date", "input", "radio", "calc":
					if fv, ok := ctx[b.ID+"_formatted"]; ok && fmt.Sprint(fv) != "" {
						val = fmt.Sprint(fv)
					} else if cv, ok := ctx[b.ID]; ok {
						val = fmt.Sprint(cv)
					}
				case "matrix_checkbox", "matrix_radio":
					if cv, ok := ctx[b.ID]; ok {
						val = fmt.Sprint(cv)
					}
				}
				if val != "" {
					outputParts = append(outputParts, val)
				}
			}
		}
	}

	sep := ""
	if len(separator) > 0 {
		sep = separator[0]
	}
	return strings.Join(outputParts, sep)
}
