package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// VerifySymbolInFile reads path and checks whether symbol is defined in it.
func VerifySymbolInFile(path, symbol string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return MatchSymbol(path, data, symbol), nil
}

// MatchSymbol verifies whether symbol is defined in content using language-aware
// regex patterns for Go, Rust, TypeScript/JavaScript, Python, Kotlin/Java, SQL,
// and Bash, falling back to word-boundary token matching for unknown extensions.
func MatchSymbol(path string, content []byte, symbol string) bool {
	sym := strings.TrimSpace(symbol)
	if sym == "" || len(content) == 0 {
		return false
	}
	escaped := regexp.QuoteMeta(sym)
	ext := strings.ToLower(filepath.Ext(path))

	patterns := symbolPatternsForExt(ext, escaped)
	for _, pat := range patterns {
		re, err := regexp.Compile(pat)
		if err != nil {
			continue
		}
		if re.Match(content) {
			return true
		}
	}
	return false
}

func symbolPatternsForExt(ext, escaped string) []string {
	switch ext {
	case ".go":
		return []string{
			fmt.Sprintf(`(?m)^\s*func\s+(?:\([^)]*\)\s*)?%s\s*(?:\[|\()`, escaped),
			fmt.Sprintf(`(?m)^\s*(?:type|const|var)\s+%s\b`, escaped),
		}
	case ".rs":
		return []string{
			fmt.Sprintf(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?(?:(?:default|const|async|unsafe)\s+)*(?:extern\s+"[^"]*"\s+)?(?:fn|struct|enum|trait|type|const|static|mod)\s+%s\b`, escaped),
			fmt.Sprintf(`(?m)^\s*macro_rules!\s+%s\b`, escaped),
		}
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return []string{
			fmt.Sprintf(`(?m)^\s*(?:export\s+(?:default\s+)?)?(?:declare\s+)?(?:abstract\s+)?(?:async\s+)?(?:function\*?|class|interface|type|enum)\s+%s\b`, escaped),
			fmt.Sprintf(`(?m)^\s*(?:export\s+)?(?:const|let|var)\s+%s\b\s*(?::[^=]+)?=`, escaped),
		}
	case ".py":
		return []string{
			fmt.Sprintf(`(?m)^\s*(?:async\s+)?def\s+%s\s*\(`, escaped),
			fmt.Sprintf(`(?m)^\s*class\s+%s\b`, escaped),
			fmt.Sprintf(`(?m)^%s\s*(?::[^=]+)?=`, escaped),
		}
	case ".kt", ".kts", ".java":
		return []string{
			fmt.Sprintf(`(?m)^\s*(?:(?:public|private|protected|internal|open|final|abstract|sealed|data|inner|static|synchronized|override|suspend|inline|operator|infix|tailrec|external)\s+)*(?:class|interface|object|enum(?:\s+class)?|record|fun|val|var)\s+%s\b`, escaped),
			fmt.Sprintf(`(?m)^\s*(?:(?:public|private|protected|static|final|abstract|synchronized|native|default)\s+)+(?:<[^>]+>\s+)?[\w\[\]<>.,?\s]+\s+%s\s*\(`, escaped),
		}
	case ".sql":
		return []string{
			fmt.Sprintf(`(?im)^\s*create\s+(?:or\s+replace\s+)?(?:(?:temp|temporary|unique)\s+)*(?:materialized\s+)?(?:table|view|function|procedure|index|trigger|type|schema)\s+(?:if\s+not\s+exists\s+)?(?:["\x60\[]?\w+["\x60\]]?\.)?["\x60\[]?%s["\x60\]]?\b`, escaped),
		}
	case ".sh", ".bash", ".zsh":
		return []string{
			fmt.Sprintf(`(?m)^\s*function\s+%s(?:\s*\(\s*\))?\s*\{?`, escaped),
			fmt.Sprintf(`(?m)^\s*%s\s*\(\s*\)\s*\{`, escaped),
			fmt.Sprintf(`(?m)^\s*(?:(?:export|readonly|local|declare(?:\s+-\w+)?)\s+)*%s=`, escaped),
		}
	default:
		return []string{
			fmt.Sprintf(`\b%s\b`, escaped),
		}
	}
}
