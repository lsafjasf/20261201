package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func ValidateOperationPlan(snapshot Snapshot, plan *OperationPlan) error {
	if plan == nil {
		return errors.New("缺少操作计划")
	}
	if plan.Kind != "group_sum_share" {
		return fmt.Errorf("不支持的计划类型: %s", plan.Kind)
	}
	if columnIndex(snapshot.Columns, plan.GroupBy) < 0 {
		return fmt.Errorf("分组列不存在: %s", plan.GroupBy)
	}
	if columnIndex(snapshot.Columns, plan.ValueColumn) < 0 {
		return fmt.Errorf("汇总列不存在: %s", plan.ValueColumn)
	}
	if plan.GroupBy == plan.ValueColumn {
		return errors.New("分组列和汇总列不能相同")
	}
	if plan.AddShare && plan.ShareColumn == "" {
		return errors.New("占比列名称不能为空")
	}
	if !plan.AddShare && plan.ShareColumn != "" {
		return errors.New("未启用占比却包含占比列")
	}
	return nil
}

func (s *FileStore) ApplyPlan(tableID, planID string) (TableView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	document, err := s.loadTableUnlocked(tableID)
	if err != nil {
		return TableView{}, err
	}
	pending, err := s.loadPlanUnlocked(planID)
	if err != nil {
		return TableView{}, err
	}
	if pending.TableID != tableID {
		return TableView{}, fmt.Errorf("%w: 计划不属于该表格", errInvalid)
	}
	if pending.BaseVersion != document.CurrentVersion {
		return TableView{}, fmt.Errorf(
			"%w: 计划基于版本 %d，当前为版本 %d，请重新生成计划",
			errConflict, pending.BaseVersion, document.CurrentVersion,
		)
	}

	current := document.Current()
	if err := ValidateOperationPlan(current, pending.Plan); err != nil {
		return TableView{}, fmt.Errorf("%w: %v", errInvalid, err)
	}
	shareColumn := ""
	if pending.Plan.AddShare {
		shareColumn = pending.Plan.ShareColumn
	}
	next, err := AggregateSumShare(
		current,
		pending.Plan.GroupBy,
		pending.Plan.ValueColumn,
		shareColumn,
	)
	if err != nil {
		return TableView{}, fmt.Errorf("%w: %v", errInvalid, err)
	}

	now := nowRFC3339()
	version := TableVersion{
		Version:   document.CurrentVersion + 1,
		CreatedAt: now,
		Label:     "应用：" + pending.Plan.Title,
		Prompt:    pending.Prompt,
		Plan:      pending.Plan,
		Snapshot:  next,
	}
	document.Versions = append(document.Versions, version)
	document.CurrentVersion = version.Version
	document.UpdatedAt = now
	if err := s.saveTableUnlocked(document); err != nil {
		return TableView{}, err
	}
	_ = os.Remove(filepath.Join(s.root, "plans", planID+".json"))
	return NewTableView(document), nil
}

func (s *FileStore) Undo(tableID string) (TableView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	document, err := s.loadTableUnlocked(tableID)
	if err != nil {
		return TableView{}, err
	}
	if document.CurrentVersion <= 1 {
		return TableView{}, fmt.Errorf("%w: 已经没有可撤销的操作", errConflict)
	}
	document.Versions = document.Versions[:document.CurrentVersion-1]
	document.CurrentVersion--
	document.UpdatedAt = nowRFC3339()
	if err := s.saveTableUnlocked(document); err != nil {
		return TableView{}, err
	}
	return NewTableView(document), nil
}
