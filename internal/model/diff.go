package model

// DiffOp 单个差异片段的类型。
type DiffOp string

const (
	OpEqual  DiffOp = "equal"
	OpInsert DiffOp = "insert"
	OpDelete DiffOp = "delete"
)

// DiffSegment 差异中的一个连续片段。
type DiffSegment struct {
	Op   DiffOp `json:"op"`
	Text string `json:"text"`
}

// DiffResult 两段文本的差异及统计。
type DiffResult struct {
	Segments []DiffSegment `json:"segments"`
	Added    int           `json:"added"`
	Removed  int           `json:"removed"`
	Changed  bool          `json:"changed"`
}
