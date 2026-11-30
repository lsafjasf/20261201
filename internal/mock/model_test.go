package mock

import (
	"strings"
	"testing"
)

func TestRewritePreservesCitations(t *testing.T) {
	result := Rewrite("第一句 [1],第二句 [2][3]。", "整理标点")
	if result.Model != Name {
		t.Fatalf("unexpected model: %s", result.Model)
	}
	for _, citation := range []string{"[1]", "[2]", "[3]"} {
		if !strings.Contains(result.Text, citation) {
			t.Fatalf("citation %s was lost: %q", citation, result.Text)
		}
	}
}
