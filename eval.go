package main

import (
	"fmt"
	"strings"
	"time"
)

// Node 是条件树节点：group 组合子节点，condition 是叶子条件。
// Negated 表示否定，作用域明确限定为本节点（组或单个条件）。
type Node struct {
	Type     string  `json:"type"` // "group" | "condition"
	Op       string  `json:"op,omitempty"`
	Field    string  `json:"field,omitempty"`
	Value    string  `json:"value,omitempty"`
	ValueTo  string  `json:"value_to,omitempty"`
	Negated  bool    `json:"negated,omitempty"`
	Children []*Node `json:"children,omitempty"`
}

// KnownFields 是系统支持的字段，未识别字段会阻止应用。
var KnownFields = map[string]bool{
	"date":   true,
	"tag":    true,
	"author": true,
}

var conditionOps = map[string]map[string]bool{
	"date":   {"after": true, "before": true, "on": true, "between": true},
	"tag":    {"contains": true},
	"author": {"equals": true},
}

// Validate 校验条件树结构；返回所有未识别字段。
func Validate(n *Node) []string {
	var unknown []string
	var walk func(node *Node)
	walk = func(node *Node) {
		if node == nil {
			return
		}
		switch node.Type {
		case "group":
			if node.Op != "and" && node.Op != "or" {
				node.Op = "and"
			}
			for _, c := range node.Children {
				walk(c)
			}
		case "condition":
			if !KnownFields[node.Field] {
				unknown = append(unknown, node.Field)
			} else if !conditionOps[node.Field][node.Op] {
				node.Op = defaultOp(node.Field)
			}
		}
	}
	walk(n)
	return unknown
}

func defaultOp(field string) string {
	switch field {
	case "date":
		return "after"
	case "tag":
		return "contains"
	case "author":
		return "equals"
	}
	return ""
}

// Apply 返回命中条件树的全部资料。
func Apply(root *Node, docs []Document) ([]Document, error) {
	if root == nil {
		return nil, fmt.Errorf("条件树为空")
	}
	if unknown := Validate(root); len(unknown) > 0 {
		return nil, fmt.Errorf("存在未识别字段: %s", strings.Join(unknown, ", "))
	}
	var out []Document
	for _, d := range docs {
		ok, err := evalNode(root, d)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, d)
		}
	}
	return out, nil
}

func evalNode(n *Node, d Document) (bool, error) {
	var result bool
	switch n.Type {
	case "group":
		if len(n.Children) == 0 {
			result = true
			break
		}
		if n.Op == "or" {
			result = false
			for _, c := range n.Children {
				ok, err := evalNode(c, d)
				if err != nil {
					return false, err
				}
				if ok {
					result = true
					break
				}
			}
		} else {
			result = true
			for _, c := range n.Children {
				ok, err := evalNode(c, d)
				if err != nil {
					return false, err
				}
				if !ok {
					result = false
					break
				}
			}
		}
	case "condition":
		r, err := evalCondition(n, d)
		if err != nil {
			return false, err
		}
		result = r
	default:
		return false, fmt.Errorf("未知节点类型 %q", n.Type)
	}
	if n.Negated {
		return !result, nil
	}
	return result, nil
}

func evalCondition(n *Node, d Document) (bool, error) {
	switch n.Field {
	case "date":
		return evalDate(n, d)
	case "tag":
		for _, t := range d.Tags {
			if strings.EqualFold(t, n.Value) {
				return true, nil
			}
		}
		return false, nil
	case "author":
		return strings.EqualFold(d.Author, n.Value), nil
	}
	return false, fmt.Errorf("未识别字段 %q", n.Field)
}

func evalDate(n *Node, d Document) (bool, error) {
	docDate, err := time.Parse("2006-01-02", d.Date)
	if err != nil {
		return false, nil
	}
	switch n.Op {
	case "on":
		return d.Date == n.Value, nil
	case "after":
		bound, err := time.Parse("2006-01-02", n.Value)
		if err != nil {
			return false, fmt.Errorf("日期格式错误: %s", n.Value)
		}
		return docDate.After(bound), nil
	case "before":
		bound, err := time.Parse("2006-01-02", n.Value)
		if err != nil {
			return false, fmt.Errorf("日期格式错误: %s", n.Value)
		}
		return docDate.Before(bound), nil
	case "between":
		from, err1 := time.Parse("2006-01-02", n.Value)
		to, err2 := time.Parse("2006-01-02", n.ValueTo)
		if err1 != nil || err2 != nil {
			return false, fmt.Errorf("日期区间格式错误")
		}
		return !docDate.Before(from) && !docDate.After(to), nil
	}
	return false, fmt.Errorf("未知日期操作 %q", n.Op)
}
