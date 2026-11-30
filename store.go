package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Store 以单个 JSON 文件持久化项目，写操作串行化并原子落盘。
type Store struct {
	mu      sync.Mutex
	path    string
	Project *Project
}

type diskState struct {
	Name        string    `json:"name"`
	Items       []Item    `json:"items"`
	Versions    []Version `json:"versions"`
	NextItemSeq int       `json:"nextItemSeq"`
	NextVerSeq  int       `json:"nextVerSeq"`
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.Project = seedProject()
			return s, s.saveLocked()
		}
		return nil, err
	}
	var st diskState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	s.Project = &Project{
		Name:        st.Name,
		Items:       st.Items,
		Versions:    st.Versions,
		nextItemSeq: st.NextItemSeq,
		nextVerSeq:  st.NextVerSeq,
	}
	return s, nil
}

// Save 在已持有锁或刚完成内存修改后落盘。
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	p := s.Project
	st := diskState{
		Name:        p.Name,
		Items:       p.Items,
		Versions:    p.Versions,
		NextItemSeq: p.nextItemSeq,
		NextVerSeq:  p.nextVerSeq,
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// seedProject 首次启动时构造示例项目，演示分组、去重与冲突。
func seedProject() *Project {
	p := &Project{Name: "项目资料摘要"}
	p.mergeMaterial("需求纪要v1",
		"项目目标是在三个月内上线资料摘要系统。\n"+
			"结论：采用本地 mock 模型即可满足演示需求。\n"+
			"风险：多来源资料的口径不一致可能导致合并错误。\n"+
			"待确认：最终交付日期需要与客户确认。")
	p.mergeMaterial("评审记录A",
		"项目目标是在三个月内上线资料摘要系统。\n"+
			"结论：需要引入人工锁定机制保护已确认内容。\n"+
			"风险：多来源资料的口径不一致，可能导致合并结果出现偏差。\n"+
			"待确认：性能指标尚不明确。")
	p.snapshot("seed", "初始示例资料合并")
	return p
}
