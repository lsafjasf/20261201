package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("记录不存在")
	ErrConflict = errors.New("状态冲突")
	ErrInvalid  = errors.New("请求不合法")
)

type Store struct {
	mu       sync.RWMutex
	dir      string
	orders   []Order
	policies []Policy
	reviews  []Review
	now      func() time.Time
}

type ordersFile struct {
	Orders []Order `json:"orders"`
}

type policiesFile struct {
	Policies []Policy `json:"policies"`
}

type reviewsFile struct {
	Reviews []Review `json:"reviews"`
}

func NewStore(dir string) (*Store, error) {
	store := &Store{dir: dir, now: time.Now}
	var ordersPayload ordersFile
	if err := readJSON(filepath.Join(dir, "orders.json"), &ordersPayload); err != nil {
		return nil, fmt.Errorf("读取订单数据: %w", err)
	}
	var policiesPayload policiesFile
	if err := readJSON(filepath.Join(dir, "policies.json"), &policiesPayload); err != nil {
		return nil, fmt.Errorf("读取政策数据: %w", err)
	}
	var reviewsPayload reviewsFile
	if err := readJSON(filepath.Join(dir, "reviews.json"), &reviewsPayload); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("读取审核数据: %w", err)
		}
	}

	store.orders = ordersPayload.Orders
	store.policies = policiesPayload.Policies
	store.reviews = reviewsPayload.Reviews
	if store.reviews == nil {
		store.reviews = []Review{}
	}
	if err := store.validate(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) validate() error {
	orderIDs := make(map[string]bool)
	for _, order := range s.orders {
		if order.ID == "" || orderIDs[order.ID] {
			return fmt.Errorf("订单编号为空或重复: %s", order.ID)
		}
		orderIDs[order.ID] = true
	}
	policyVersions := make(map[string]bool)
	for _, policy := range s.policies {
		if policy.Version == "" || policyVersions[policy.Version] {
			return fmt.Errorf("政策版本为空或重复: %s", policy.Version)
		}
		policyVersions[policy.Version] = true
	}
	return nil
}

func readJSON(path string, target any) error {
	payload, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(payload, target); err != nil {
		return fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tempFile, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempName := tempFile.Name()
	defer os.Remove(tempName)

	encoder := json.NewEncoder(tempFile)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func (s *Store) saveOrders() error {
	return writeJSONFile(filepath.Join(s.dir, "orders.json"), ordersFile{Orders: s.orders})
}

func (s *Store) saveReviews() error {
	return writeJSONFile(filepath.Join(s.dir, "reviews.json"), reviewsFile{Reviews: s.reviews})
}

func (s *Store) policyByVersion(version string) (Policy, bool) {
	for _, policy := range s.policies {
		if policy.Version == version {
			return policy, true
		}
	}
	return Policy{}, false
}

func (s *Store) orderIndex(orderID string) int {
	for index := range s.orders {
		if s.orders[index].ID == orderID {
			return index
		}
	}
	return -1
}

func (s *Store) reviewsForOrder(orderID string) []Review {
	result := make([]Review, 0)
	for _, review := range s.reviews {
		if review.OrderID == orderID {
			result = append(result, review)
		}
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left].Version > result[right].Version
	})
	return result
}

func (s *Store) latestReview(orderID string) *Review {
	reviews := s.reviewsForOrder(orderID)
	if len(reviews) == 0 {
		return nil
	}
	return &reviews[0]
}

func (s *Store) ListOrders() []OrderSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]OrderSummary, 0, len(s.orders))
	for _, order := range s.orders {
		reviews := s.reviewsForOrder(order.ID)
		summary := OrderSummary{
			ID:               order.ID,
			Number:           order.Number,
			CustomerName:     order.Customer.Name,
			AmountCents:      order.AmountCents,
			Currency:         order.Currency,
			Status:           order.Status,
			CategoryName:     order.CategoryName,
			PolicyVersion:    order.PolicyVersion,
			EvidencePercent:  0,
			ReviewCount:      len(reviews),
			EvidenceRevision: order.EvidenceRevision,
			UpdatedAt:        order.UpdatedAt,
			ReviewStatus:     "missing",
		}
		if len(reviews) > 0 {
			current := reviews[0]
			summary.EvidencePercent = current.EvidenceCompleteness.Percent
			summary.ConflictingCount = current.EvidenceCompleteness.ConflictingCount
			summary.ReviewID = current.ID
			summary.ReviewVersion = current.Version
			summary.ReviewStatus = current.Status
			summary.ModelSuggestion = current.Model.Suggestion
			summary.ManualRequired = current.ManualRequired
			summary.HitsCount = len(current.Rules.Hits)
			summary.ReviewEvidenceRevision = current.EvidenceRevision
			summary.ReviewStale = current.EvidenceRevision != order.EvidenceRevision
		}
		summaries = append(summaries, summary)
	}
	return summaries
}

func (s *Store) Detail(orderID string) (OrderDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.detailLocked(orderID)
}

func (s *Store) detailLocked(orderID string) (OrderDetail, error) {
	index := s.orderIndex(orderID)
	if index < 0 {
		return OrderDetail{}, fmt.Errorf("%w: 订单 %s", ErrNotFound, orderID)
	}
	order := s.orders[index]
	policy, ok := s.policyByVersion(order.PolicyVersion)
	if !ok {
		return OrderDetail{}, fmt.Errorf("%w: 订单引用的政策版本 %s 不存在", ErrConflict, order.PolicyVersion)
	}
	reviews := s.reviewsForOrder(order.ID)
	detail := OrderDetail{
		Order:   order,
		Policy:  policy,
		Reviews: reviews,
	}
	if len(reviews) > 0 {
		current := reviews[0]
		detail.CurrentReview = &current
		detail.ReviewStale = current.EvidenceRevision != order.EvidenceRevision
	}
	return detail, nil
}

func newID(prefix string) string {
	randomBytes := make([]byte, 4)
	if _, err := rand.Read(randomBytes); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().Format("20060102"), strings.ToUpper(hex.EncodeToString(randomBytes)))
}
