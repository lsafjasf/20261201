package engine

import (
	"errors"
	"sort"
	"time"

	"followup/internal/models"
	"followup/internal/store"
)

var (
	ErrConflict     = errors.New("conflict")
	ErrNotRevocable = errors.New("task is not revocable")
	ErrInvalidState = errors.New("invalid state")
)

const recentDays = 7

type actionSpec struct {
	Type    string
	Title   string
	Minutes int
	Keyword string
}

var actionSpecs = []actionSpec{
	{Type: "send_quote", Title: "发送报价单与产品资料", Minutes: 30, Keyword: "报价"},
	{Type: "followup_call", Title: "安排跟进电话", Minutes: 30, Keyword: "电话"},
	{Type: "schedule_demo", Title: "预约产品演示", Minutes: 60, Keyword: "演示"},
	{Type: "onsite_visit", Title: "安排上门拜访", Minutes: 120, Keyword: "上门"},
}

func specByType(t string) actionSpec {
	for _, spec := range actionSpecs {
		if spec.Type == t {
			return spec
		}
	}
	return actionSpec{}
}

func actionMinutes(t string) time.Duration {
	spec := specByType(t)
	if spec.Minutes == 0 {
		return 30 * time.Minute
	}
	return time.Duration(spec.Minutes) * time.Minute
}

// Engine 承载候选动作生成与状态流转规则。
type Engine struct {
	store *store.Store
	now   func() time.Time
}

func New(s *store.Store) *Engine {
	return &Engine{store: s, now: time.Now}
}

// WithClock 注入时钟，主要用于测试。
func (e *Engine) WithClock(clock func() time.Time) *Engine {
	e.now = clock
	return e
}

// Generate 为指定客户（customerID 为空则全部客户）刷新候选动作并落盘。
func (e *Engine) Generate(customerID string) ([]models.Suggestion, error) {
	now := e.now()
	err := e.store.Mutate(func(d *models.StoreData) error {
		targets := d.Customers
		if customerID != "" {
			targets = filterCustomers(targets, customerID)
			if len(targets) == 0 {
				return store.ErrNotFound
			}
		}
		ids := make(map[string]bool, len(targets))
		for _, customer := range targets {
			ids[customer.ID] = true
		}
		// 已采纳/已忽略的历史候选保留，仅重建仍处于 pending 的部分。
		kept := make([]models.Suggestion, 0, len(d.Suggestions))
		for _, sug := range d.Suggestions {
			if ids[sug.CustomerID] && sug.Status == models.SuggestionPending {
				continue
			}
			kept = append(kept, sug)
		}
		existingIDs := suggestionIDs(d.Suggestions)
		for _, customer := range targets {
			candidates := e.buildCandidates(now, customer, d)
			for _, candidate := range candidates {
				candidate.ID = store.NextID("sug", existingIDs)
				existingIDs = append(existingIDs, candidate.ID)
				candidate.CreatedAt = now
				kept = append(kept, candidate)
			}
		}
		d.Suggestions = kept
		return nil
	})
	if err != nil {
		return nil, err
	}
	data := e.store.Snapshot()
	out := data.Suggestions
	if customerID != "" {
		out = filterSuggestions(out, customerID)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func filterCustomers(in []models.Customer, id string) []models.Customer {
	for _, customer := range in {
		if customer.ID == id {
			return []models.Customer{customer}
		}
	}
	return nil
}

func filterSuggestions(in []models.Suggestion, id string) []models.Suggestion {
	out := make([]models.Suggestion, 0)
	for _, sug := range in {
		if sug.CustomerID == id {
			out = append(out, sug)
		}
	}
	return out
}

func suggestionIDs(in []models.Suggestion) []string {
	out := make([]string, len(in))
	for i, sug := range in {
		out[i] = sug.ID
	}
	return out
}

func taskIDs(in []models.Task) []string {
	out := make([]string, len(in))
	for i, task := range in {
		out[i] = task.ID
	}
	return out
}

func openTasks(tasks []models.Task, customerID string) []models.Task {
	out := make([]models.Task, 0)
	for _, task := range tasks {
		if task.CustomerID != customerID {
			continue
		}
		if task.Status == models.TaskNotStarted || task.Status == models.TaskInProgress {
			out = append(out, task)
		}
	}
	return out
}

func recentComms(comms []models.Communication, customerID string, now time.Time) []models.Communication {
	out := make([]models.Communication, 0)
	for _, comm := range comms {
		if comm.CustomerID != customerID {
			continue
		}
		if now.Sub(comm.At) <= recentDays*24*time.Hour {
			out = append(out, comm)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}
