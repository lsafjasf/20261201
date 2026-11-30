package main

// seedMock 填充本地 mock 合同数据。
func seedMock(s *Store) {
	s.Contracts = []Contract{
		{ID: "C-1001", Customer: "云帆科技", Owner: "张伟", StartDate: "2025-12-15", EndDate: "2026-12-15", Amount: 12000000, Status: "active"},
		{ID: "C-1002", Customer: "恒信物流", Owner: "李娜", StartDate: "2026-01-01", EndDate: "2027-01-01", Amount: 8600000, Status: "active"},
		{ID: "C-1003", Customer: "蓝湾零售", Owner: "王强", StartDate: "2025-06-30", EndDate: "2026-06-30", Amount: 5400000, Status: "active"},
	}
	s.Plans = nil
	s.Tasks = nil
	s.Events = []Event{{Time: nowISO(), Type: "seed", Message: "已加载本地 mock 合同数据"}}
	s.seq = 0
}
