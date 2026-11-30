package diff

import "policy-diff/internal/store"

type charOp struct {
	kind byte // '=' 相同, '-' 删除, '+' 新增
	ch   rune
}

// CharSegments 基于字符级 LCS 输出两份文本的增删片段。
// 旧文本中不等的片段表示删除，新文本中不等的片段表示新增。
func CharSegments(oldText, newText string) (oldSegs, newSegs []store.Segment) {
	oldRunes := []rune(oldText)
	newRunes := []rune(newText)

	rows, cols := len(oldRunes)+1, len(newRunes)+1
	lcs := make([][]int, rows)
	for i := range lcs {
		lcs[i] = make([]int, cols)
	}
	for i := 1; i < rows; i++ {
		for j := 1; j < cols; j++ {
			if oldRunes[i-1] == newRunes[j-1] {
				lcs[i][j] = lcs[i-1][j-1] + 1
			} else if lcs[i-1][j] >= lcs[i][j-1] {
				lcs[i][j] = lcs[i-1][j]
			} else {
				lcs[i][j] = lcs[i][j-1]
			}
		}
	}

	var ops []charOp
	i, j := len(oldRunes), len(newRunes)
	for i > 0 && j > 0 {
		switch {
		case oldRunes[i-1] == newRunes[j-1]:
			ops = append(ops, charOp{'=', oldRunes[i-1]})
			i--
			j--
		case lcs[i-1][j] >= lcs[i][j-1]:
			ops = append(ops, charOp{'-', oldRunes[i-1]})
			i--
		default:
			ops = append(ops, charOp{'+', newRunes[j-1]})
			j--
		}
	}
	for ; i > 0; i-- {
		ops = append(ops, charOp{'-', oldRunes[i-1]})
	}
	for ; j > 0; j-- {
		ops = append(ops, charOp{'+', newRunes[j-1]})
	}

	for l, r := 0, len(ops)-1; l < r; l, r = l+1, r-1 {
		ops[l], ops[r] = ops[r], ops[l]
	}

	oldSegs = collect(ops, []byte{'=', '-'})
	newSegs = collect(ops, []byte{'=', '+'})
	return oldSegs, newSegs
}

func collect(ops []charOp, keep []byte) []store.Segment {
	want := func(kind byte) bool {
		for _, k := range keep {
			if k == kind {
				return true
			}
		}
		return false
	}

	var segs []store.Segment
	var buf []rune
	equal := false
	flush := func() {
		if len(buf) > 0 {
			segs = append(segs, store.Segment{Text: string(buf), Equal: equal})
			buf = nil
		}
	}
	for _, op := range ops {
		if !want(op.kind) {
			continue
		}
		curEqual := op.kind == '='
		if len(buf) > 0 && curEqual != equal {
			flush()
		}
		equal = curEqual
		buf = append(buf, op.ch)
	}
	flush()
	return segs
}
