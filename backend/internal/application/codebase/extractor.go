package codebase

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
)

// ─── 语言检测 ─────────────────────────────────────────────────────────────────

// detectLanguage 根据文件扩展名返回语言标识。
func detectLanguage(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx", ".mjs":
		return "javascript"
	case ".py":
		return "python"
	case ".java":
		return "java"
	case ".rs":
		return "rust"
	case ".rb":
		return "ruby"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".cxx", ".hpp":
		return "cpp"
	case ".cs":
		return "csharp"
	case ".php":
		return "php"
	case ".swift":
		return "swift"
	case ".kt", ".kts":
		return "kotlin"
	case ".sh", ".bash":
		return "shell"
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	case ".md", ".mdx":
		return "markdown"
	case ".sql":
		return "sql"
	case ".proto":
		return "protobuf"
	default:
		return "text"
	}
}

// isIndexableFile 判断文件是否应该被索引。
// 排除：二进制、vendor、node_modules、隐藏目录、生成文件等。
func isIndexableFile(filePath string) bool {
	lower := strings.ToLower(filePath)

	// 跳过隐藏文件和常见忽略目录
	parts := strings.Split(filepath.ToSlash(lower), "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return false
		}
		switch part {
		case "vendor", "node_modules", "dist", "build", "out",
			"target", "__pycache__", ".git", "coverage",
			"testdata", "fixtures", "mocks":
			return false
		}
	}

	lang := detectLanguage(filePath)
	switch lang {
	case "go", "typescript", "javascript", "python", "java", "rust",
		"ruby", "c", "cpp", "csharp", "php", "swift", "kotlin",
		"shell", "sql", "protobuf", "yaml", "markdown":
		return true
	default:
		return false
	}
}

// ─── 代码结构提取 ──────────────────────────────────────────────────────────────

// Symbol 表示从源文件中提取到的顶级符号（函数/类/接口/类型等）。
type Symbol struct {
	Name      string
	Kind      string // function | class | interface | type | method
	StartLine int
	EndLine   int
}

// ExtractSymbols 从源文件内容中提取顶级符号。
// 使用基于正则的轻量级方法，不依赖 AST 解析器。
func ExtractSymbols(content, language string) []Symbol {
	switch language {
	case "go":
		return extractGoSymbols(content)
	case "typescript", "javascript":
		return extractTSSymbols(content)
	case "python":
		return extractPythonSymbols(content)
	case "java", "csharp", "kotlin":
		return extractJavaLikeSymbols(content)
	case "rust":
		return extractRustSymbols(content)
	default:
		return nil
	}
}

var (
	goFuncRe  = regexp.MustCompile(`(?m)^func\s+(?:\([^)]+\)\s+)?(\w+)\s*\(`)
	goTypeRe  = regexp.MustCompile(`(?m)^type\s+(\w+)\s+(struct|interface)`)
)

func extractGoSymbols(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var symbols []Symbol

	for i, line := range lines {
		if m := goFuncRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			kind := "function"
			if strings.Contains(line, ") ") {
				kind = "method"
			}
			symbols = append(symbols, Symbol{Name: m[1], Kind: kind, StartLine: i + 1, EndLine: end + 1})
		}
		if m := goTypeRe.FindStringSubmatch(line); len(m) > 2 {
			end := findBlockEnd(lines, i)
			kind := "class"
			if m[2] == "interface" {
				kind = "interface"
			}
			symbols = append(symbols, Symbol{Name: m[1], Kind: kind, StartLine: i + 1, EndLine: end + 1})
		}
	}
	return symbols
}

var (
	tsFuncRe   = regexp.MustCompile(`(?m)^(?:export\s+)?(?:async\s+)?function\s+(\w+)`)
	tsClassRe  = regexp.MustCompile(`(?m)^(?:export\s+)?(?:abstract\s+)?class\s+(\w+)`)
	tsArrowRe  = regexp.MustCompile(`(?m)^(?:export\s+)?const\s+(\w+)\s*=\s*(?:async\s+)?\(`)
	tsIntfRe   = regexp.MustCompile(`(?m)^(?:export\s+)?interface\s+(\w+)`)
)

func extractTSSymbols(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var symbols []Symbol
	for i, line := range lines {
		if m := tsFuncRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "function", StartLine: i + 1, EndLine: end + 1})
		}
		if m := tsClassRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "class", StartLine: i + 1, EndLine: end + 1})
		}
		if m := tsArrowRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "function", StartLine: i + 1, EndLine: end + 1})
		}
		if m := tsIntfRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "interface", StartLine: i + 1, EndLine: end + 1})
		}
	}
	return symbols
}

var (
	pyFuncRe  = regexp.MustCompile(`(?m)^def\s+(\w+)\s*\(`)
	pyClassRe = regexp.MustCompile(`(?m)^class\s+(\w+)[\s:(]`)
)

func extractPythonSymbols(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var symbols []Symbol
	for i, line := range lines {
		if m := pyFuncRe.FindStringSubmatch(line); len(m) > 1 {
			end := findIndentedBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "function", StartLine: i + 1, EndLine: end + 1})
		}
		if m := pyClassRe.FindStringSubmatch(line); len(m) > 1 {
			end := findIndentedBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "class", StartLine: i + 1, EndLine: end + 1})
		}
	}
	return symbols
}

var javaFuncRe = regexp.MustCompile(`(?m)^\s+(?:public|private|protected|static|\s)+[\w<>\[\]]+\s+(\w+)\s*\(`)
var javaClassRe = regexp.MustCompile(`(?m)^(?:public\s+)?(?:abstract\s+)?(?:class|interface|enum)\s+(\w+)`)

func extractJavaLikeSymbols(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var symbols []Symbol
	for i, line := range lines {
		if m := javaFuncRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "function", StartLine: i + 1, EndLine: end + 1})
		}
		if m := javaClassRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "class", StartLine: i + 1, EndLine: end + 1})
		}
	}
	return symbols
}

var (
	rustFnRe     = regexp.MustCompile(`(?m)^(?:pub\s+)?(?:async\s+)?fn\s+(\w+)`)
	rustStructRe = regexp.MustCompile(`(?m)^(?:pub\s+)?struct\s+(\w+)`)
	rustEnumRe   = regexp.MustCompile(`(?m)^(?:pub\s+)?enum\s+(\w+)`)
	rustTraitRe  = regexp.MustCompile(`(?m)^(?:pub\s+)?trait\s+(\w+)`)
)

func extractRustSymbols(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var symbols []Symbol
	for i, line := range lines {
		if m := rustFnRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "function", StartLine: i + 1, EndLine: end + 1})
		}
		if m := rustStructRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "class", StartLine: i + 1, EndLine: end + 1})
		}
		if m := rustEnumRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "class", StartLine: i + 1, EndLine: end + 1})
		}
		if m := rustTraitRe.FindStringSubmatch(line); len(m) > 1 {
			end := findBlockEnd(lines, i)
			symbols = append(symbols, Symbol{Name: m[1], Kind: "interface", StartLine: i + 1, EndLine: end + 1})
		}
	}
	return symbols
}

// findBlockEnd 从 startLine 起，找到花括号块结束的行索引（0-based）。
func findBlockEnd(lines []string, startLine int) int {
	depth := 0
	for i := startLine; i < len(lines); i++ {
		for _, ch := range lines[i] {
			if ch == '{' {
				depth++
			} else if ch == '}' {
				depth--
				if depth == 0 {
					return i
				}
			}
		}
	}
	return min(startLine+100, len(lines)-1)
}

// findIndentedBlockEnd 用于 Python：找到缩进块结束的行索引（0-based）。
func findIndentedBlockEnd(lines []string, startLine int) int {
	if startLine+1 >= len(lines) {
		return startLine
	}
	baseIndent := countIndent(lines[startLine])
	for i := startLine + 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if countIndent(line) <= baseIndent {
			return i - 1
		}
	}
	return len(lines) - 1
}

func countIndent(line string) int {
	count := 0
	for _, ch := range line {
		if ch == ' ' {
			count++
		} else if ch == '\t' {
			count += 4
		} else {
			break
		}
	}
	return count
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ─── 导入提取 ─────────────────────────────────────────────────────────────────

var (
	goImportRe = regexp.MustCompile(`"([^"]+)"`)
	tsImportRe = regexp.MustCompile(`from\s+['"]([^'"]+)['"]`)
	pyImportRe = regexp.MustCompile(`(?m)^(?:import|from)\s+([\w.]+)`)
)

// ExtractImports 从文件内容中提取导入的模块/包路径，返回 JSON 数组字符串。
func ExtractImports(content, language string) string {
	var imports []string
	switch language {
	case "go":
		for _, m := range goImportRe.FindAllStringSubmatch(content, -1) {
			imports = append(imports, m[1])
		}
	case "typescript", "javascript":
		for _, m := range tsImportRe.FindAllStringSubmatch(content, -1) {
			if strings.HasPrefix(m[1], ".") {
				imports = append(imports, m[1])
			}
		}
	case "python":
		for _, m := range pyImportRe.FindAllStringSubmatch(content, -1) {
			imports = append(imports, m[1])
		}
	}
	// 去重
	seen := make(map[string]bool, len(imports))
	unique := imports[:0]
	for _, imp := range imports {
		if !seen[imp] {
			seen[imp] = true
			unique = append(unique, imp)
		}
	}
	b, _ := json.Marshal(unique)
	return string(b)
}

// ─── 文件内容截断 ──────────────────────────────────────────────────────────────

const maxRawContentBytes = 32 * 1024 // 32 KB：超过此大小截断以防止单个 unit 过大

// TruncateRawContent 截断超大文件内容，保留前后各一半。
func TruncateRawContent(content string, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = maxRawContentBytes
	}
	if len(content) <= maxBytes {
		return content
	}
	half := maxBytes / 2
	return content[:half] + "\n// ... (content truncated) ...\n" + content[len(content)-half:]
}
