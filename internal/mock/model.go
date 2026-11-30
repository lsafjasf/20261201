package mock

import (
	"strings"
)

const Name = "local-mock-v1"

type Result struct {
	Text  string `json:"text"`
	Model string `json:"model"`
	Note  string `json:"note"`
}

// Rewrite deliberately avoids inventing facts or changing citation tokens.
// It demonstrates the model integration with a deterministic local response.
func Rewrite(text, instruction string) Result {
	cleaned := strings.Join(strings.Fields(text), " ")
	cleaned = strings.ReplaceAll(cleaned, " ,", "，")
	cleaned = strings.ReplaceAll(cleaned, " .", "。")
	cleaned = strings.ReplaceAll(cleaned, ",", "，")
	cleaned = strings.ReplaceAll(cleaned, ";", "；")

	note := "本地 mock 已整理空白和标点，保留全部引用编号。"
	if strings.TrimSpace(instruction) != "" {
		note = "本地 mock 已按“" + strings.TrimSpace(instruction) + "”整理文本，保留全部引用编号。"
	}
	return Result{Text: cleaned, Model: Name, Note: note}
}
