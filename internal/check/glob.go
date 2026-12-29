package check

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// NormalizeRepoPath cleans and slash-normalizes a repository-relative path.
func NormalizeRepoPath(p string) string {
	clean := path.Clean(filepath.ToSlash(strings.TrimSpace(p)))
	clean = strings.TrimPrefix(clean, "./")
	if clean == "." {
		return ""
	}
	return clean
}

// MatchGlob reports whether repoPath matches pattern.
// Supports '*', '?', '**' (zero or more path segments), and trailing '/' directory prefixes.
func MatchGlob(pattern, repoPath string) bool {
	pat := filepath.ToSlash(strings.TrimSpace(pattern))
	target := NormalizeRepoPath(repoPath)
	if pat == "" || target == "" {
		return false
	}
	pat = strings.TrimPrefix(pat, "./")
	if strings.HasSuffix(pat, "/") {
		prefix := strings.TrimSuffix(pat, "/")
		return target == prefix || strings.HasPrefix(target, prefix+"/")
	}

	reStr := globToRegex(pat)
	re, err := regexp.Compile(reStr)
	if err != nil {
		return false
	}
	return re.MatchString(target)
}

func globToRegex(pat string) string {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '*':
			if i+1 < len(pat) && pat[i+1] == '*' {
				// '**/' matches zero or more directories
				if i+2 < len(pat) && pat[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 2
				} else {
					b.WriteString(".*")
					i++
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(pat[i])))
		}
	}
	b.WriteString("$")
	return b.String()
}
