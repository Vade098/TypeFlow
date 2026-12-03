package system

import (
	"strings"
	"unicode"
)

// Standard 1:1 physical key mapping between US QWERTY and Russian ЙЦУКЕН.
var enToRuMap = map[rune]rune{
	// Lowercase
	'q': 'й', 'w': 'ц', 'e': 'у', 'r': 'к', 't': 'е', 'y': 'н', 'u': 'г',
	'i': 'ш', 'o': 'щ', 'p': 'з', '[': 'х', ']': 'ъ', 'a': 'ф', 's': 'ы',
	'd': 'в', 'f': 'а', 'g': 'п', 'h': 'р', 'j': 'о', 'k': 'л', 'l': 'д',
	';': 'ж', '\'': 'э', 'z': 'я', 'x': 'ч', 'c': 'с', 'v': 'м', 'b': 'и',
	'n': 'т', 'm': 'ь', ',': 'б', '.': 'ю', '/': '.', '`': 'ё',
	// Uppercase
	'Q': 'Й', 'W': 'Ц', 'E': 'У', 'R': 'К', 'T': 'Е', 'Y': 'Н', 'U': 'Г',
	'I': 'Ш', 'O': 'Щ', 'P': 'З', '{': 'Х', '}': 'Ъ', 'A': 'Ф', 'S': 'Ы',
	'D': 'В', 'F': 'А', 'G': 'П', 'H': 'Р', 'J': 'О', 'K': 'Л', 'L': 'Д',
	':': 'Ж', '"': 'Э', 'Z': 'Я', 'X': 'Ч', 'C': 'С', 'V': 'М', 'B': 'И',
	'N': 'Т', 'M': 'Ь', '<': 'Б', '>': 'Ю', '?': ',', '~': 'Ё',
	// Shifted symbols
	'@': '"', '#': '№', '$': ';', '^': ':', '&': '?', '|': '/',
}

var ruToEnMap = map[rune]rune{}

// Transliteration table RU -> EN
var translitRuToEnMap = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "h", 'ц': "c", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// Transliteration table EN -> RU
var translitEnToRuMap = map[rune]string{
	'a': "а", 'b': "б", 'c': "ц", 'd': "д", 'e': "е", 'f': "ф", 'g': "г",
	'h': "х", 'i': "и", 'j': "й", 'k': "к", 'l': "л", 'm': "м", 'n': "н",
	'o': "о", 'p': "п", 'q': "к", 'r': "р", 's': "с", 't': "т", 'u': "у",
	'v': "в", 'w': "в", 'x': "кс", 'y': "ы", 'z': "з",
}

// Custom aliases for common medical / desktop triggers
var customLayoutAliases = map[string]string{
	"fxf": "бца",
	",wf": "бца",
	"бца": "fxf",
}

func init() {
	for k, v := range enToRuMap {
		ruToEnMap[v] = k
	}
}

// EnToRu converts text typed in English layout into Russian layout.
func EnToRu(text string) string {
	var sb strings.Builder
	sb.Grow(len(text))
	for _, ch := range text {
		if ru, ok := enToRuMap[ch]; ok {
			sb.WriteRune(ru)
		} else {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

// RuToEn converts text typed in Russian layout into English layout.
func RuToEn(text string) string {
	var sb strings.Builder
	sb.Grow(len(text))
	for _, ch := range text {
		if en, ok := ruToEnMap[ch]; ok {
			sb.WriteRune(en)
		} else {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

// TranslitRuToEn transliterates Russian Cyrillic text into Latin letters.
func TranslitRuToEn(text string) string {
	var sb strings.Builder
	for _, ch := range text {
		lower := unicode.ToLower(ch)
		if rep, ok := translitRuToEnMap[lower]; ok {
			if unicode.IsUpper(ch) && len(rep) > 0 {
				sb.WriteString(strings.ToUpper(rep))
			} else {
				sb.WriteString(rep)
			}
		} else {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

// TranslitEnToRu phonetically transliterates Latin text into Russian letters.
func TranslitEnToRu(text string) string {
	var sb strings.Builder
	for _, ch := range text {
		lower := unicode.ToLower(ch)
		if rep, ok := translitEnToRuMap[lower]; ok {
			if unicode.IsUpper(ch) && len(rep) > 0 {
				sb.WriteString(strings.ToUpper(rep))
			} else {
				sb.WriteString(rep)
			}
		} else {
			sb.WriteRune(ch)
		}
	}
	return sb.String()
}

// GetLayoutVariants returns all possible layout variants and transliterations.
func GetLayoutVariants(text string) []string {
	if text == "" {
		return []string{""}
	}

	var variants []string
	seen := make(map[string]bool)

	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			variants = append(variants, s)
		}
	}

	add(text)
	add(EnToRu(text))
	add(RuToEn(text))
	add(TranslitRuToEn(text))
	add(TranslitEnToRu(text))

	lower := strings.ToLower(text)
	if alias, ok := customLayoutAliases[lower]; ok {
		add(alias)
	}

	return variants
}

// GetTriggerVariants returns all lowercase trigger variants for precompiling into an O(1) hash map.
func GetTriggerVariants(trigger string) []string {
	clean := strings.TrimSpace(trigger)
	if clean == "" {
		return nil
	}

	var variants []string
	seen := make(map[string]bool)

	add := func(s string) {
		sLower := strings.ToLower(strings.TrimSpace(s))
		if sLower != "" && !seen[sLower] {
			seen[sLower] = true
			variants = append(variants, sLower)
		}
	}

	add(clean)
	add(EnToRu(clean))
	add(RuToEn(clean))
	add(TranslitRuToEn(clean))
	add(TranslitEnToRu(clean))

	// Transliteration with 'ц' -> 'ts'
	tsTranslit := strings.ReplaceAll(clean, "ц", "ts")
	tsTranslit = strings.ReplaceAll(tsTranslit, "Ц", "ts")
	if tsTranslit != clean {
		add(TranslitRuToEn(tsTranslit))
		add(tsTranslit)
	}

	// Leading dot / slash / 'ю' variations for cross-layout typing:
	// In Russian layout, '.' is typed on the '/' key (VK_OEM_2).
	// In English layout, '.' is typed on the '.' key (VK_OEM_PERIOD), which produces 'ю' in Russian.
	prefixes := []string{".", "/", "ю"}
	for _, pfx := range prefixes {
		if strings.HasPrefix(clean, pfx) {
			rest := clean[len(pfx):]
			ruRest := EnToRu(rest)
			enRest := RuToEn(rest)

			// 1. Russian layout with dot (e.g. .бца)
			add("." + ruRest)
			// 2. English physical keys for Russian dot (e.g. /,wf)
			add("/" + enRest)
			// 3. English layout with English period (e.g. .,wf)
			add("." + enRest)
			// 4. Russian layout with period typed on English '.' key (e.g. юбца)
			add("ю" + ruRest)
			add("ю" + enRest)
			// 5. Transliteration variants (e.g. .bca, .btsa, /bca, /btsa)
			t1 := TranslitRuToEn(ruRest)
			add("." + t1)
			add("/" + t1)
			t2 := strings.ReplaceAll(ruRest, "ц", "ts")
			t2 = strings.ReplaceAll(t2, "Ц", "ts")
			add("." + TranslitRuToEn(t2))
			add("/" + TranslitRuToEn(t2))
		}
	}

	cleanLower := strings.ToLower(clean)
	if alias, ok := customLayoutAliases[cleanLower]; ok {
		add(alias)
		add(EnToRu(alias))
		add(RuToEn(alias))
	}

	// Reverse aliases
	for k, v := range customLayoutAliases {
		if v == cleanLower {
			add(k)
		}
	}

	return variants
}

// MatchTrigger checks whether typed text matches the trigger under any layout combination.
func MatchTrigger(typed, trigger string, caseSensitive ...bool) bool {
	if typed == "" || trigger == "" {
		return false
	}

	cs := len(caseSensitive) > 0 && caseSensitive[0]
	tClean := trigger
	typedClean := typed
	if !cs {
		tClean = strings.ToLower(tClean)
		typedClean = strings.ToLower(typedClean)
	}

	if typedClean == tClean {
		return true
	}

	if EnToRu(typedClean) == tClean || RuToEn(typedClean) == tClean {
		return true
	}

	if customLayoutAliases[typedClean] == tClean || customLayoutAliases[tClean] == typedClean {
		return true
	}

	if TranslitEnToRu(typedClean) == tClean || TranslitRuToEn(typedClean) == tClean {
		return true
	}

	return false
}

// MatchesSearch checks if target contains all words of query regardless of keyboard layout.
func MatchesSearch(query, target string) bool {
	qTrim := strings.TrimSpace(query)
	if qTrim == "" {
		return true
	}
	if target == "" {
		return false
	}

	words := strings.Fields(strings.ToLower(qTrim))
	tLower := strings.ToLower(target)

	for _, w := range words {
		wordMatched := false
		if strings.Contains(tLower, w) {
			wordMatched = true
		} else {
			for _, qVar := range GetLayoutVariants(w) {
				if strings.Contains(tLower, strings.ToLower(qVar)) {
					wordMatched = true
					break
				}
			}
		}
		if !wordMatched {
			return false
		}
	}
	return true
}
