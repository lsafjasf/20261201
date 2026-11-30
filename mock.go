package main

import (
	"sort"
	"strings"
	"unicode"
)

// Term is a glossary entry mapping a source phrase to its target translation.
type Term struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Note   string `json:"note,omitempty"`
	// Locked is true once the user has reviewed/saved the entry; ambiguous
	// terms stay pending until their glossary entry is locked.
	Locked bool `json:"locked,omitempty"`
}

// Segment is one aligned source/translation block of the document.
type Segment struct {
	ID          string `json:"id"`
	Type        string `json:"type"` // heading, paragraph, list, quote, code
	Prefix      string `json:"prefix,omitempty"`
	Source      string `json:"source"`
	Translation string `json:"translation"`
	Status      string `json:"status"` // pending, translated, confirmed, edited
	Note        string `json:"note,omitempty"`
	Edited      bool   `json:"edited"`
}

// builtinDict is the local mock model's bilingual lexicon (zh -> en).
var builtinDict = map[string]string{
	"机器学习": "machine learning", "深度学习": "deep learning",
	"神经网络": "neural network", "人工智能": "artificial intelligence",
	"自然语言处理": "natural language processing", "数据库": "database",
	"服务器": "server", "接口": "API", "文档": "document",
	"翻译": "translation", "术语": "terminology", "术语表": "glossary",
	"模型": "model", "系统": "system", "用户": "user",
	"数据": "data", "文件": "file", "功能": "feature",
	"性能": "performance", "安全": "security", "测试": "test",
	"部署": "deployment", "配置": "configuration", "开发": "development",
	"应用": "application", "算法": "algorithm", "开源": "open source",
	"版本": "version", "项目": "project", "代码": "code",
	"示例": "example", "安装": "installation", "使用": "usage",
	"支持": "support", "更新": "update", "错误": "error",
	"默认": "default", "参数": "parameter", "函数": "function",
	"模块": "module", "组件": "component", "框架": "framework",
	"语言": "language", "工具": "tool", "平台": "platform",
	"服务": "service", "网络": "network", "存储": "storage",
	"缓存": "cache", "内存": "memory", "进程": "process",
	"线程": "thread", "请求": "request", "响应": "response",
	"客户端": "client", "浏览器": "browser", "页面": "page",
	"内容": "content", "标题": "title", "列表": "list",
	"表格": "table", "图片": "image", "链接": "link",
	"注意": "note", "警告": "warning", "重要": "important",
	"简单": "simple", "快速": "quick", "高效": "efficient",
	"可靠": "reliable", "强大": "powerful", "灵活": "flexible",
	"可以": "can", "需要": "need", "提供": "provide",
	"包括": "include", "运行": "run", "构建": "build",
	"管理": "manage", "创建": "create", "编辑": "edit",
	"保存": "save", "删除": "delete", "查看": "view",
	"搜索": "search", "导入": "import", "导出": "export",
	"同步": "sync", "备份": "backup", "恢复": "restore",
	"权限": "permission", "角色": "role", "团队": "team",
	"工作流": "workflow", "自动化": "automation", "集成": "integration",
	"扩展": "extension", "插件": "plugin", "主题": "theme",
	"模板": "template", "设置": "settings", "选项": "option",
	"命令": "command", "终端": "terminal", "脚本": "script",
	"环境": "environment", "变量": "variable", "路径": "path",
	"目录": "directory", "仓库": "repository", "提交": "commit",
	"分支": "branch", "合并": "merge", "发布": "release",
	"下载": "download", "上传": "upload", "段落": "paragraph",
	"校对": "proofreading", "确认": "confirm", "状态": "status",
	"指南": "guide", "介绍": "introduction", "如何": "how to",
	"主要": "main", "训练": "training", "控制": "control",
	"自定义": "custom", "开始": "start", "任务": "task",
	"结果": "result", "生产": "production", "完成": "complete",
	"加速": "acceleration", "命令行": "command line", "取决于": "depends on",
	"通过": "via", "全部": "all", "请": "please", "以及": "and",
	"和": "and", "与": "and", "并": "and", "或": "or",
	"在": "in", "是": "is", "为": "for", "将": "will",
	"其": "its", "中": "in", "本": "this", "该": "the",
	"此": "this", "各": "each", "多": "multiple", "新": "new",
	"前": "before", "后": "after", "内": "within", "间": "between",
	"的": "", "了": "", "个": "", "之": "", "有": "has",
}

// ambiguousTerms lists source words whose translation is context dependent.
var ambiguousTerms = map[string][]string{
	"接口": {"API", "interface"},
	"应用": {"application", "apply"},
	"运行": {"run", "runtime"},
	"服务": {"service", "serve"},
	"模型": {"model", "pattern"},
}

var en2zhDict = buildReverseDict()

func buildReverseDict() map[string]string {
	rev := make(map[string]string, len(builtinDict))
	for zh, en := range builtinDict {
		rev[strings.ToLower(en)] = zh
	}
	return rev
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

// detectDirection returns "zh-en" when the text is mostly Chinese.
func detectDirection(text string) string {
	cjk, latin := 0, 0
	for _, r := range text {
		switch {
		case isCJK(r):
			cjk++
		case unicode.IsLetter(r):
			latin++
		}
	}
	if cjk >= latin {
		return "zh-en"
	}
	return "en-zh"
}

// sortedKeys returns dictionary keys ordered longest-first for greedy matching.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		li, lj := len([]rune(keys[i])), len([]rune(keys[j]))
		if li != lj {
			return li > lj
		}
		return keys[i] < keys[j]
	})
	return keys
}

// segmentMarkdown splits markdown into aligned translatable blocks.
func segmentMarkdown(md string) []Segment {
	var segs []Segment
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	inCode := false
	var codeBuf []string
	var para []string
	seq := 0

	flushPara := func() {
		if len(para) == 0 {
			return
		}
		seq++
		segs = append(segs, Segment{
			ID:     segID(seq),
			Type:   "paragraph",
			Source: strings.Join(para, " "),
		})
		para = nil
	}
	flushCode := func() {
		seq++
		segs = append(segs, Segment{
			ID:     segID(seq),
			Type:   "code",
			Source: strings.Join(codeBuf, "\n"),
		})
		codeBuf = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				flushCode()
				inCode = false
			} else {
				flushPara()
				inCode = true
			}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			continue
		}
		if trimmed == "" {
			flushPara()
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			flushPara()
			hashes := trimmed
			for i, r := range trimmed {
				if r != '#' {
					hashes = trimmed[:i]
					break
				}
			}
			seq++
			segs = append(segs, Segment{
				ID:     segID(seq),
				Type:   "heading",
				Prefix: hashes + " ",
				Source: strings.TrimSpace(strings.TrimPrefix(trimmed, hashes)),
			})
			continue
		}
		if marker, rest, ok := splitListItem(trimmed); ok {
			flushPara()
			seq++
			segs = append(segs, Segment{
				ID:     segID(seq),
				Type:   "list",
				Prefix: marker + " ",
				Source: rest,
			})
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			flushPara()
			seq++
			segs = append(segs, Segment{
				ID:     segID(seq),
				Type:   "quote",
				Prefix: "> ",
				Source: strings.TrimSpace(strings.TrimPrefix(trimmed, ">")),
			})
			continue
		}
		para = append(para, trimmed)
	}
	flushPara()
	if inCode {
		flushCode()
	}
	return segs
}

func segID(n int) string {
	return "seg-" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func splitListItem(s string) (marker, rest string, ok bool) {
	for _, m := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(s, m) {
			return strings.TrimSpace(m), strings.TrimSpace(s[len(m):]), true
		}
	}
	for i, r := range s {
		if unicode.IsDigit(r) {
			continue
		}
		if (r == '.' || r == ')') && i > 0 && i+1 < len(s) && s[i+1] == ' ' {
			return s[:i+1], strings.TrimSpace(s[i+2:]), true
		}
		return "", "", false
	}
	return "", "", false
}

// translateText is the local mock model: greedy longest-match dictionary
// translation. Glossary entries override the builtin lexicon. It returns the
// translation plus the number of uncovered source tokens (used to flag
// segments that need human confirmation).
func translateText(src, direction string, glossary []Term) (string, int) {
	if direction == "zh-en" {
		dict := make(map[string]string, len(builtinDict)+len(glossary))
		for k, v := range builtinDict {
			dict[k] = v
		}
		for _, t := range glossary {
			if t.Source != "" && t.Target != "" {
				dict[t.Source] = t.Target
			}
		}
		return translateZH(src, dict)
	}
	dict := make(map[string]string, len(en2zhDict)+len(glossary))
	for k, v := range en2zhDict {
		dict[k] = v
	}
	for _, t := range glossary {
		if t.Source != "" && t.Target != "" {
			dict[strings.ToLower(t.Source)] = t.Target
		}
	}
	return translateEN(src, dict)
}

func translateZH(src string, dict map[string]string) (string, int) {
	keys := sortedKeys(dict)
	runes := []rune(src)
	var out strings.Builder
	uncovered := 0
	lastIsWord := false
	lastIsCJK := false
	emitWord := func(w string) {
		if w == "" {
			return
		}
		if lastIsWord || lastIsCJK {
			out.WriteByte(' ')
		}
		out.WriteString(w)
		lastIsWord = true
		lastIsCJK = false
	}
	for i := 0; i < len(runes); {
		matched := false
		for _, k := range keys {
			kr := []rune(k)
			if i+len(kr) <= len(runes) && string(runes[i:i+len(kr)]) == k {
				emitWord(dict[k])
				i += len(kr)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		r := runes[i]
		switch {
		case isCJK(r):
			if lastIsWord || lastIsCJK {
				out.WriteByte(' ')
			}
			out.WriteRune(r)
			lastIsWord = false
			lastIsCJK = true
			uncovered++
		case r == '，' || r == ',':
			out.WriteString(", ")
			lastIsWord = false
			lastIsCJK = false
		case r == '。':
			out.WriteString(". ")
			lastIsWord = false
			lastIsCJK = false
		case r == '；':
			out.WriteString("; ")
			lastIsWord = false
			lastIsCJK = false
		case r == '：':
			out.WriteString(": ")
			lastIsWord = false
			lastIsCJK = false
		case r == '！':
			out.WriteString("! ")
			lastIsWord = false
			lastIsCJK = false
		case r == '？':
			out.WriteString("? ")
			lastIsWord = false
			lastIsCJK = false
		case r == '（':
			out.WriteString(" (")
			lastIsWord = false
			lastIsCJK = false
		case r == '）':
			out.WriteString(") ")
			lastIsWord = false
			lastIsCJK = false
		case r == '、':
			out.WriteString(", ")
			lastIsWord = false
			lastIsCJK = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			j := i
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j])) {
				j++
			}
			emitWord(string(runes[i:j]))
			i = j
			continue
		default:
			out.WriteRune(r)
			lastIsWord = false
			lastIsCJK = false
		}
		i++
	}
	return strings.TrimSpace(out.String()), uncovered
}

func translateEN(src string, dict map[string]string) (string, int) {
	keys := sortedKeys(dict)
	lower := strings.ToLower(src)
	var out strings.Builder
	uncovered := 0
	i := 0
	for i < len(src) {
		matched := false
		for _, k := range keys {
			if strings.HasPrefix(lower[i:], k) && wordBoundary(lower, i, len(k)) {
				out.WriteString(dict[k])
				i += len(k)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		c := src[i]
		if isWordByte(c) {
			j := i
			for j < len(src) && isWordByte(src[j]) {
				j++
			}
			out.WriteString(src[i:j])
			uncovered++
			i = j
			continue
		}
		out.WriteByte(c)
		i++
	}
	return strings.TrimSpace(joinCJK(out.String())), uncovered
}

// joinCJK removes spaces between adjacent CJK characters for natural output.
func joinCJK(s string) string {
	runes := []rune(s)
	var out strings.Builder
	for i, r := range runes {
		if r == ' ' && i > 0 && i+1 < len(runes) && isCJK(runes[i-1]) && isCJK(runes[i+1]) {
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func isWordByte(c byte) bool {
	return c == '_' || c == '-' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func wordBoundary(s string, start, length int) bool {
	if start > 0 && isWordByte(s[start-1]) {
		return false
	}
	end := start + length
	if end < len(s) && isWordByte(s[end]) {
		return false
	}
	return true
}

// extractGlossary builds a glossary from dictionary terms present in the doc.
func extractGlossary(source, direction string) []Term {
	var terms []Term
	if direction == "zh-en" {
		for _, zh := range sortedKeys(builtinDict) {
			if strings.Contains(source, zh) {
				terms = append(terms, Term{Source: zh, Target: builtinDict[zh]})
			}
		}
		return terms
	}
	lower := strings.ToLower(source)
	for _, en := range sortedKeys(en2zhDict) {
		if strings.Contains(lower, en) {
			terms = append(terms, Term{Source: en, Target: en2zhDict[en]})
		}
	}
	return terms
}

// pendingReason explains why a segment needs human confirmation, or "".
func pendingReason(source, direction string, uncovered int, glossary []Term) string {
	if uncovered >= 3 {
		if direction == "zh-en" {
			return "包含词典未覆盖的中文内容，机翻可能不完整"
		}
		return "contains words outside the mock lexicon"
	}
	pinned := make(map[string]bool)
	for _, t := range glossary {
		if t.Locked {
			pinned[t.Source] = true
		}
	}
	var hits []string
	for term, options := range ambiguousTerms {
		if pinned[term] {
			continue
		}
		inSource := strings.Contains(source, term)
		if direction == "en-zh" {
			inSource = false
			for _, opt := range options {
				if strings.Contains(strings.ToLower(source), opt) {
					inSource = true
					break
				}
			}
		}
		if inSource {
			hits = append(hits, term)
		}
	}
	if len(hits) > 0 {
		return "存在多义术语：" + strings.Join(hits, "、") + "，请在术语表中确认译法"
	}
	return ""
}
