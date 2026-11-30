package main

import (
	"fmt"
	"strings"
	"time"
)

type AddEvidenceInput struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	FileName string `json:"fileName"`
	Note     string `json:"note"`
	State    string `json:"state"`
	AddedBy  string `json:"addedBy"`
}

type ReReviewInput struct {
	Operator string `json:"operator"`
}

type DecisionInput struct {
	Outcome  string `json:"outcome"`
	Operator string `json:"operator"`
	Opinion  string `json:"opinion"`
}

func (s *Store) InitializeReviews(actor string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	created := 0
	for _, order := range s.orders {
		if len(s.reviewsForOrder(order.ID)) > 0 {
			continue
		}
		policy, ok := s.policyByVersion(order.PolicyVersion)
		if !ok {
			return created, fmt.Errorf("%w: 订单 %s 引用的政策版本不存在", ErrConflict, order.ID)
		}
		s.reviews = append(s.reviews, newReview(order, policy, 1, "", actor, now))
		created++
	}
	if created == 0 {
		return 0, nil
	}
	if err := s.saveReviews(); err != nil {
		return 0, fmt.Errorf("初始化审核版本: %w", err)
	}
	return created, nil
}

func (s *Store) AddEvidence(orderID string, input AddEvidenceInput) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.orderIndex(orderID)
	if index < 0 {
		return Order{}, fmt.Errorf("%w: 订单 %s", ErrNotFound, orderID)
	}
	order := &s.orders[index]
	policy, ok := s.policyByVersion(order.PolicyVersion)
	if !ok {
		return Order{}, fmt.Errorf("%w: 政策版本 %s 不存在", ErrConflict, order.PolicyVersion)
	}

	input.Kind = strings.TrimSpace(input.Kind)
	input.Label = strings.TrimSpace(input.Label)
	input.FileName = strings.TrimSpace(input.FileName)
	input.Note = strings.TrimSpace(input.Note)
	input.AddedBy = strings.TrimSpace(input.AddedBy)
	input.State = strings.TrimSpace(input.State)
	if input.State == "" {
		input.State = EvidenceValid
	}
	if input.AddedBy == "" {
		return Order{}, fmt.Errorf("%w: 补充材料必须记录操作者", ErrInvalid)
	}
	if input.State != EvidenceValid && input.State != EvidenceConflicting {
		return Order{}, fmt.Errorf("%w: 材料状态必须为 valid 或 conflicting", ErrInvalid)
	}

	matchedRequirement := false
	for _, requirement := range policy.RequiredEvidence {
		if requirement.Kind != input.Kind {
			continue
		}
		matchedRequirement = true
		if input.Label == "" {
			input.Label = requirement.Label
		}
		break
	}
	if !matchedRequirement {
		return Order{}, fmt.Errorf("%w: 材料类型不属于当前政策要求", ErrInvalid)
	}
	if input.FileName == "" && input.Note == "" {
		return Order{}, fmt.Errorf("%w: 文件名和材料说明不能同时为空", ErrInvalid)
	}

	now := s.now().UTC().Format(time.RFC3339)
	evidence := Evidence{
		ID:       newID("EV"),
		Kind:     input.Kind,
		Label:    input.Label,
		State:    input.State,
		FileName: input.FileName,
		Note:     input.Note,
		AddedBy:  input.AddedBy,
		AddedAt:  now,
	}
	previousEvidence := append([]Evidence(nil), order.Evidence...)
	previousRevision := order.EvidenceRevision
	previousUpdatedAt := order.UpdatedAt

	order.Evidence = append(order.Evidence, evidence)
	order.EvidenceRevision++
	order.UpdatedAt = now
	if err := s.saveOrders(); err != nil {
		order.Evidence = previousEvidence
		order.EvidenceRevision = previousRevision
		order.UpdatedAt = previousUpdatedAt
		return Order{}, fmt.Errorf("保存补充材料: %w", err)
	}
	return *order, nil
}

func (s *Store) ReReview(orderID string, input ReReviewInput) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.orderIndex(orderID)
	if index < 0 {
		return Review{}, fmt.Errorf("%w: 订单 %s", ErrNotFound, orderID)
	}
	input.Operator = strings.TrimSpace(input.Operator)
	if input.Operator == "" {
		return Review{}, fmt.Errorf("%w: 重新审核必须记录操作者", ErrInvalid)
	}
	order := s.orders[index]
	policy, ok := s.policyByVersion(order.PolicyVersion)
	if !ok {
		return Review{}, fmt.Errorf("%w: 政策版本 %s 不存在", ErrConflict, order.PolicyVersion)
	}

	reviews := s.reviewsForOrder(order.ID)
	previousReviewID := ""
	nextVersion := 1
	if len(reviews) > 0 {
		previousReviewID = reviews[0].ID
		nextVersion = reviews[0].Version + 1
	}
	review := newReview(order, policy, nextVersion, previousReviewID, input.Operator, s.now())

	previousReviews := append([]Review(nil), s.reviews...)
	if len(reviews) > 0 && reviews[0].Status == ReviewPending {
		for reviewIndex := range s.reviews {
			if s.reviews[reviewIndex].ID == previousReviewID {
				s.reviews[reviewIndex].Status = ReviewSuperseded
				s.reviews[reviewIndex].SupersededBy = review.ID
				break
			}
		}
	}
	s.reviews = append(s.reviews, review)
	if err := s.saveReviews(); err != nil {
		s.reviews = previousReviews
		return Review{}, fmt.Errorf("保存审核版本: %w", err)
	}
	return review, nil
}

func (s *Store) Decide(orderID string, input DecisionInput) (Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.orderIndex(orderID)
	if index < 0 {
		return Review{}, fmt.Errorf("%w: 订单 %s", ErrNotFound, orderID)
	}
	input.Outcome = strings.TrimSpace(input.Outcome)
	input.Operator = strings.TrimSpace(input.Operator)
	input.Opinion = strings.TrimSpace(input.Opinion)
	if input.Outcome != OutcomeApprove && input.Outcome != OutcomeReject {
		return Review{}, fmt.Errorf("%w: 审批结果必须为 approve 或 reject", ErrInvalid)
	}
	if input.Operator == "" {
		return Review{}, fmt.Errorf("%w: 审批操作者不能为空", ErrInvalid)
	}
	if input.Opinion == "" {
		return Review{}, fmt.Errorf("%w: 审批意见不能为空", ErrInvalid)
	}

	order := s.orders[index]
	current := s.latestReview(order.ID)
	if current == nil {
		return Review{}, fmt.Errorf("%w: 订单尚无审核版本", ErrConflict)
	}
	if current.Status != ReviewPending {
		return Review{}, fmt.Errorf("%w: 当前审核版本已归档，不能重复审批", ErrConflict)
	}
	if current.EvidenceRevision != order.EvidenceRevision {
		return Review{}, fmt.Errorf("%w: 材料已更新，请重新审核后再审批", ErrConflict)
	}
	if input.Outcome == OutcomeApprove && !current.EvidenceCompleteness.Complete {
		return Review{}, fmt.Errorf("%w: 证据材料不完整，不能通过退款", ErrConflict)
	}

	now := s.now().UTC().Format(time.RFC3339)
	decision := &Decision{
		Outcome:   input.Outcome,
		Operator:  input.Operator,
		Opinion:   input.Opinion,
		DecidedAt: now,
	}
	status := ReviewApproved
	if input.Outcome == OutcomeReject {
		status = ReviewRejected
	}

	previousReviews := append([]Review(nil), s.reviews...)
	for reviewIndex := range s.reviews {
		if s.reviews[reviewIndex].ID != current.ID {
			continue
		}
		s.reviews[reviewIndex].Decision = decision
		s.reviews[reviewIndex].Status = status
		if err := s.saveReviews(); err != nil {
			s.reviews = previousReviews
			return Review{}, fmt.Errorf("保存审批意见: %w", err)
		}
		return s.reviews[reviewIndex], nil
	}
	return Review{}, fmt.Errorf("%w: 当前审核版本不存在", ErrConflict)
}
