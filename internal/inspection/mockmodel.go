package inspection

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const MockModelName = "mock-vision-v1-local"

// ErrModelFailed 表示 mock 模型被显式要求失败（用于演示重试）。
var ErrModelFailed = errors.New("mock model failure injected")

// AnalyzePhoto 是本地 mock 模型：不依赖外部服务，
// 根据图片内容的哈希给出确定性的“识别结果”。
func AnalyzePhoto(req AnalysisRequest, forceFail bool) (AnalysisResponse, error) {
	if forceFail {
		return AnalysisResponse{}, ErrModelFailed
	}
	sum := sha256.Sum256([]byte(req.MimeType + "|" + req.DataURL))
	short := hex.EncodeToString(sum[:])[:8]

	tags := []string{"表面正常", "轻微锈蚀", "标签清晰", "存在划痕", "光照不足"}
	idx := int(sum[0]) % len(tags)
	confidence := 70 + int(sum[1])%30

	analysis := "模型识别：" + tags[idx] +
		"（置信度 " + itoa(confidence) + "%，样本 " + short + "）"
	return AnalysisResponse{Analysis: analysis, Model: MockModelName}, nil
}

// ShouldForceFail 解析请求头，判断是否要求 mock 模型返回失败。
func ShouldForceFail(header string) bool {
	for _, part := range strings.Split(header, ",") {
		if strings.TrimSpace(strings.ToLower(part)) == "fail" {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}
