package core

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// PhraseToken represents a sequential parsed token from PhraseExpress text.
type PhraseToken struct {
	Type    string // "text" or "macro"
	Content string
}

// ParsePhraseTokens splits PhraseExpress template text into sequential tokens:
// ('text', text_content) and ('macro', macro_content), handling nested braces.
func ParsePhraseTokens(text string) []PhraseToken {
	var tokens []PhraseToken
	i := 0
	n := len(text)
	var lastText []rune
	runes := []rune(text)
	nRunes := len(runes)

	for i < nRunes {
		if i+1 < nRunes && runes[i] == '{' && runes[i+1] == '#' {
			if len(lastText) > 0 {
				tokens = append(tokens, PhraseToken{Type: "text", Content: string(lastText)})
				lastText = nil
			}

			start := i
			depth := 0
			for i < nRunes {
				if runes[i] == '{' {
					depth++
				} else if runes[i] == '}' {
					depth--
					if depth == 0 {
						i++
						break
					}
				}
				i++
			}
			tokens = append(tokens, PhraseToken{Type: "macro", Content: string(runes[start:i])})
		} else {
			lastText = append(lastText, runes[i])
			i++
		}
	}

	if len(lastText) > 0 {
		tokens = append(tokens, PhraseToken{Type: "text", Content: string(lastText)})
	}

	_ = n
	return tokens
}

// ParseMacroArgs parses a single PhraseExpress macro: '{#command -arg1 val1 -arg2 val2 -flag ...}'.
// Returns (command, args_dict, flags_set).
func ParseMacroArgs(macroStr string) (string, map[string]string, map[string]bool) {
	inner := strings.TrimSpace(macroStr[2 : len(macroStr)-1])
	parts := strings.SplitN(inner, " ", 2)
	cmd := parts[0]
	rest := ""
	if len(parts) > 1 {
		rest = parts[1]
	}

	var tokens []string
	runes := []rune(rest)
	n := len(runes)
	i := 0
	var cur []rune
	depth := 0

	for i < n {
		ch := runes[i]
		if ch == '{' {
			depth++
			cur = append(cur, ch)
			i++
		} else if ch == '}' {
			depth--
			cur = append(cur, ch)
			i++
		} else if ch == '-' && depth == 0 && (i == 0 || runes[i-1] == ' ' || runes[i-1] == '\t' || runes[i-1] == '\n') {
			if len(cur) > 0 {
				val := string(cur)
				if strings.HasSuffix(val, " ") {
					val = val[:len(val)-1]
				}
				tokens = append(tokens, val)
				cur = nil
			}
			cur = append(cur, '-')
			i++
		} else {
			cur = append(cur, ch)
			i++
		}
	}

	if len(cur) > 0 {
		tokens = append(tokens, string(cur))
	}

	args := make(map[string]string)
	flags := make(map[string]bool)

	for _, tok := range tokens {
		if !strings.HasPrefix(tok, "-") {
			continue
		}
		sp := strings.SplitN(tok[1:], " ", 2)
		k := sp[0]
		v := ""
		if len(sp) > 1 {
			v = sp[1]
		}
		if k == "required" {
			flags[k] = true
		} else {
			args[k] = v
		}
	}

	return cmd, args, flags
}

// ImportPhraseExpress converts PhraseExpress template syntax string into a TypeFlow Template model.
func ImportPhraseExpress(
	content string,
	title string,
	trigger string,
	folderID *string,
	templateID string,
) *Template {
	tokens := ParsePhraseTokens(content)
	var blocks []Block
	parentItemsMap := make(map[string]string) // option_label -> parent_block_id

	for idx, tok := range tokens {
		if tok.Type == "text" {
			blocks = append(blocks, Block{
				ID:      fmt.Sprintf("b_text_%d", idx),
				Type:    "text",
				Content: tok.Content,
			})
		} else if tok.Type == "macro" {
			cmd, args, flags := ParseMacroArgs(tok.Content)
			varName := strings.TrimSpace(args["variablename"])
			label := strings.TrimSpace(args["text"])
			if label == "" {
				label = varName
			}
			bID := varName
			if bID == "" {
				bID = label
			}
			if bID == "" {
				bID = fmt.Sprintf("b_macro_%d", idx)
			}
			visgroup := strings.TrimSpace(args["visgroup"])

			if cmd == "datetime" {
				fmtArg := args["f"]
				if fmtArg == "" {
					fmtArg = "dd.mm.yyyy"
				}
				normFmt := "%d.%m.%Y"
				if strings.Contains(fmtArg, "%") {
					normFmt = fmtArg
				} else if fmtArg != "dd.mm.yyyy" {
					normFmt = fmtArg
				}

				dateLabel := label
				if dateLabel == "" {
					dateLabel = "Дата"
				}

				blocks = append(blocks, Block{
					ID:     bID,
					Type:   "date",
					Format: normFmt,
					Label:  dateLabel,
				})

			} else if cmd == "forminput" {
				inputTypeCode := strings.TrimSpace(args["type"])
				if inputTypeCode == "" {
					inputTypeCode = "0"
				}

				if inputTypeCode == "0" {
					embed := args["embeddata"]
					autoTime := false
					if embed != "" {
						if decoded, err := base64.StdEncoding.DecodeString(embed); err == nil {
							decStr := string(decoded)
							if strings.Contains(decStr, "replace") && strings.Contains(decStr, ":") {
								autoTime = true
							}
						}
					}

					checkStr := strings.ToLower(label + " " + varName)
					if strings.Contains(checkStr, "время") || strings.Contains(checkStr, "time") {
						autoTime = true
					}

					b := Block{
						ID:             bID,
						Type:           "input",
						Label:          label,
						Default:        args["def"],
						Required:       flags["required"],
						AutoTimeFormat: autoTime,
					}
					if visgroup != "" {
						b.ShowIf = &ShowIf{Visgroup: visgroup}
					}
					blocks = append(blocks, b)

				} else if inputTypeCode == "6" {
					itemsStr := args["items"]
					var items []string
					if itemsStr != "" {
						items = strings.Split(itemsStr, "|")
					}
					valsStr := args["vals"]
					var vals []string
					if valsStr != "" {
						vals = strings.Split(valsStr, "|")
					}

					var options []Option
					for iIdx, item := range items {
						outV := ""
						if iIdx < len(vals) {
							outV = vals[iIdx]
						}
						options = append(options, Option{Label: item, Output: outV})
						parentItemsMap[strings.TrimSpace(item)] = bID
					}

					defArg := args["def"]
					defaultChoice := ""
					if len(items) > 0 {
						defaultChoice = items[0]
					}
					if defArg != "" {
						for iIdx, item := range items {
							outV := ""
							if iIdx < len(vals) {
								outV = vals[iIdx]
							}
							if defArg == item || defArg == outV {
								defaultChoice = item
								break
							}
						}
					}

					b := Block{
						ID:      bID,
						Type:    "radio",
						Label:   label,
						Options: options,
						Default: defaultChoice,
					}
					if visgroup != "" {
						b.ShowIf = &ShowIf{Visgroup: visgroup}
					}
					blocks = append(blocks, b)

				} else if inputTypeCode == "2" || inputTypeCode == "3" {
					mType := "matrix_checkbox"
					if inputTypeCode == "3" {
						mType = "matrix_radio"
					}
					itemsStr := args["items"]
					var cols []string
					if itemsStr != "" {
						cols = strings.Split(itemsStr, "|")
					}
					valsStr := args["vals"]
					var colVals []string
					if valsStr != "" {
						colVals = strings.Split(valsStr, "|")
					}

					rowlabelsStr := args["rowlabels"]
					var rows []string
					if rowlabelsStr != "" {
						rows = strings.Split(rowlabelsStr, "|")
					}
					rowvalsStr := args["rowvals"]
					var rowPrefixes []string
					if rowvalsStr != "" {
						rowPrefixes = strings.Split(rowvalsStr, "|")
					}

					valsDict := make(map[string]map[string]string)
					for rIdx, r := range rows {
						rPre := ""
						if rIdx < len(rowPrefixes) {
							rPre = rowPrefixes[rIdx]
						}
						valsDict[r] = make(map[string]string)
						for cIdx, c := range cols {
							cVal := c
							if cIdx < len(colVals) {
								cVal = colVals[cIdx]
							}
							comb := rPre + cVal
							valsDict[r][c] = comb
							if strings.TrimSpace(c) != c {
								valsDict[r][strings.TrimSpace(c)] = comb
							}
						}
					}

					rowEmptyDict := make(map[string]string)
					rowEmptyStr := args["rowemptyvals"]
					if rowEmptyStr != "" {
						reVals := strings.Split(rowEmptyStr, "|")
						for idx, r := range rows {
							if idx < len(reVals) {
								rowEmptyDict[r] = reVals[idx]
							} else {
								rowEmptyDict[r] = ""
							}
						}
					}

					rowenumVal := "\n"
					if reArg, ok := args["rowenum"]; ok {
						if strings.Contains(reArg, "{#asc 13") || strings.Contains(reArg, "{#asc 10") {
							rowenumVal = "\n"
						} else {
							rowenumVal = reArg
						}
					}

					enumVal := ", "
					if v, ok := args["enum"]; ok {
						enumVal = v
					}
					lastenumVal := ", "
					if v, ok := args["lastenum"]; ok {
						lastenumVal = v
					}

					b := Block{
						ID:           bID,
						Type:         mType,
						Label:        label,
						Rows:         rows,
						Cols:         cols,
						Vals:         valsDict,
						RowEmptyVals: rowEmptyDict,
						RowEnum:      rowenumVal,
						Enum:         enumVal,
						LastEnum:     lastenumVal,
					}
					if visgroup != "" {
						b.ShowIf = &ShowIf{Visgroup: visgroup}
					}
					blocks = append(blocks, b)
				}
			}
		}
	}

	// Second pass: resolve show_if visgroups to parent block_id
	for i := range blocks {
		if blocks[i].ShowIf != nil && blocks[i].ShowIf.Visgroup != "" {
			vg := strings.TrimSpace(blocks[i].ShowIf.Visgroup)
			if parentID, ok := parentItemsMap[vg]; ok {
				blocks[i].ShowIf = &ShowIf{FieldID: parentID, Equals: vg}
			} else {
				blocks[i].ShowIf = nil
			}
		}
	}

	finalID := templateID
	if finalID == "" {
		finalID = GenerateUUID()
	}
	finalTitle := title
	if finalTitle == "" {
		finalTitle = "Импортированный шаблон"
	}
	finalTrigger := trigger

	return &Template{
		ID:        finalID,
		Title:     finalTitle,
		FolderID:  folderID,
		Trigger:   finalTrigger,
		Blocks:    blocks,
		UpdatedAt: NowISO(),
	}
}

// CP1251 table for byte values 0x80 to 0xFF
var cp1251Runes = [128]rune{
	0x0402, 0x0403, 0x201A, 0x0453, 0x201E, 0x2026, 0x2020, 0x2021,
	0x20AC, 0x2030, 0x0409, 0x2039, 0x040A, 0x040C, 0x040B, 0x040F,
	0x0452, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x0098, 0x2122, 0x0459, 0x203A, 0x045A, 0x045C, 0x045B, 0x045F,
	0x00A0, 0x040E, 0x045E, 0x0408, 0x00A4, 0x0490, 0x00A6, 0x00A7,
	0x0401, 0x00A9, 0x0404, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x0407,
	0x00B0, 0x00B1, 0x0406, 0x0456, 0x0491, 0x00B5, 0x00B6, 0x00B7,
	0x0451, 0x2116, 0x0454, 0x00BB, 0x0458, 0x0405, 0x0455, 0x0457,
	0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0416, 0x0417,
	0x0418, 0x0419, 0x041A, 0x041B, 0x041C, 0x041D, 0x041E, 0x041F,
	0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427,
	0x0428, 0x0429, 0x042A, 0x042B, 0x042C, 0x042D, 0x042E, 0x042F,
	0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0436, 0x0437,
	0x0438, 0x0439, 0x043A, 0x043B, 0x043C, 0x043D, 0x043E, 0x043F,
	0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447,
	0x0448, 0x0449, 0x044A, 0x044B, 0x044C, 0x044D, 0x044E, 0x044F,
}

// DecodeWindows1251 decodes bytes in CP1251 (Windows-1251) into UTF-8 string.
func DecodeWindows1251(raw []byte) string {
	var builder strings.Builder
	builder.Grow(len(raw))
	for _, b := range raw {
		if b < 0x80 {
			builder.WriteByte(b)
		} else {
			builder.WriteRune(cp1251Runes[b-0x80])
		}
	}
	return builder.String()
}

// ImportPhraseExpressFile reads a PhraseExpress .txt file and returns the converted Template.
func ImportPhraseExpressFile(
	filepathStr string,
	title *string,
	trigger *string,
	folderID *string,
	templateID *string,
	encoding *string,
) (*Template, error) {
	raw, err := os.ReadFile(filepathStr)
	if err != nil {
		return nil, err
	}

	content := ""

	// Check for UTF-8 BOM
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		content = string(raw[3:])
	} else if encoding != nil && *encoding != "" && *encoding != "auto" {
		enc := strings.ToLower(*encoding)
		if enc == "cp1251" || enc == "windows-1251" {
			content = DecodeWindows1251(raw)
		} else if enc == "utf-8" || enc == "utf8" {
			content = string(raw)
		}
	}

	if content == "" {
		if utf8.Valid(raw) {
			content = string(raw)
		} else {
			// Try CP1251 fallback for Windows Cyrillic files
			content = DecodeWindows1251(raw)
		}
	}

	// Normalize line endings to standard '\n'
	content = strings.ReplaceAll(content, "\r\n", "\n")

	baseName := strings.TrimSuffix(filepath.Base(filepathStr), filepath.Ext(filepathStr))
	finalTitle := baseName
	if title != nil && *title != "" {
		finalTitle = *title
	}

	finalTrigger := strings.ReplaceAll(strings.ToLower(baseName), " ", "")
	if trigger != nil {
		finalTrigger = *trigger
	}

	var tid string
	if templateID != nil {
		tid = *templateID
	}

	return ImportPhraseExpress(content, finalTitle, finalTrigger, folderID, tid), nil
}
