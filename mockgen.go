package main

import (
	"strings"
)

// mockRewrite 是本地 mock 模型:不调用外部服务,按风格确定性地改写话术。
//   - formal   正式:仅调整句式,完整保留事实与承诺边界。
//   - concise  简洁:压缩表达,可能省略末尾补充句(用于演示遗漏事实标记)。
//   - warm     热情:加入口语化措辞,可能引入承诺词(用于演示新增承诺标记)。
func mockRewrite(sc *Script, text, style string) string {
	sentences := splitSentences(text)

	replacer := strings.NewReplacer(
		"我们", "我司",
		"你们", "贵方",
		"现在", "目前",
		"非常", "十分",
	)
	for i, s := range sentences {
		sentences[i] = replacer.Replace(s)
	}

	var body string
	switch style {
	case "concise":
		if len(sentences) > 2 {
			sentences = sentences[:len(sentences)-1]
		}
		body = strings.Join(sentences, "")
	case "warm":
		body = strings.Join(sentences, "")
		body += "我们保证让您满意,期待您的回复!"
	default: // formal
		body = strings.Join(sentences, "")
	}

	out := body
	if rule, ok := channelRules[sc.Channel]; ok && rule.NeedSalutation &&
		sc.Salutation != "" && !strings.Contains(out, sc.Salutation) {
		out = sc.Salutation + "," + out
	}
	return out
}

func splitSentences(text string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range text {
		cur.WriteRune(r)
		if r == '。' || r == '!' || r == '?' || r == '！' || r == '？' || r == '\n' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}
