package diff

import "testing"

func TestCompareClassifiesAllChangeTypes(t *testing.T) {
	oldDoc := "# 标题\n\n保留段落\n\n待修改段落介绍系统功能\n\n将被删除的段落"
	newDoc := "# 标题\n\n保留段落\n\n待修改段落介绍平台全新功能\n\n全新增加的段落"

	rows := Compare(oldDoc, newDoc)
	counts := map[string]int{}
	for _, row := range rows {
		counts[row.Type]++
	}

	if counts[Unchanged] != 2 {
		t.Fatalf("expected 2 unchanged rows, got %v: %+v", counts, rows)
	}
	if counts[Added] != 1 || counts[Removed] != 1 {
		t.Fatalf("expected one added and one removed row, got %+v", counts)
	}
	if counts[Modified] != 1 {
		t.Fatalf("expected one modified row, got %+v", counts)
	}

	for _, row := range rows {
		if row.Type == Modified {
			if row.Old == nil || row.New == nil {
				t.Fatalf("modified row must have both sides: %+v", row)
			}
			if row.Similarity < similarityThreshold {
				t.Fatalf("modified row similarity below threshold: %+v", row)
			}
		}
	}
}

func TestCompareRowIDsAreUniqueAndOrdered(t *testing.T) {
	rows := Compare("甲\n\n乙\n\n丙", "甲\n\n乙改\n\n丁")
	seen := map[int]bool{}
	for i, row := range rows {
		if row.ID != i {
			t.Fatalf("row id %d does not match index %d", row.ID, i)
		}
		if seen[row.ID] {
			t.Fatalf("duplicate row id %d", row.ID)
		}
		seen[row.ID] = true
	}
}

func TestSimilarity(t *testing.T) {
	if Similarity("", "") != 0 {
		t.Fatal("empty strings should have zero similarity")
	}
	identical := Similarity("系统功能介绍", "系统功能介绍")
	if identical != 1 {
		t.Fatalf("identical strings should score 1, got %f", identical)
	}
	related := Similarity("待修改段落介绍系统功能", "待修改段落介绍平台全新功能")
	unrelated := Similarity("完全不同的内容描述", "另外一段毫无关联文本")
	if related <= unrelated {
		t.Fatalf("related score %f should exceed unrelated score %f", related, unrelated)
	}
}
