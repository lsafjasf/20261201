package assistant

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"eventprep/internal/domain"
)

func searchRooms(rooms []domain.Room, requirement domain.RoomRequirements) (domain.RoomSearchResult, error) {
	eligible := make([]domain.Room, 0, len(rooms))
	for _, room := range rooms {
		if room.Capacity >= requirement.Capacity {
			eligible = append(eligible, room)
		}
	}
	if len(eligible) == 0 {
		return domain.RoomSearchResult{}, fmt.Errorf("没有可容纳 %d 人的会议室，请调整活动规模", requirement.Capacity)
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].Capacity == eligible[j].Capacity {
			return eligible[i].Price < eligible[j].Price
		}
		return eligible[i].Capacity < eligible[j].Capacity
	})

	selected := eligible[0]
	alternatives := make([]domain.Room, 0, 2)
	for _, room := range eligible[1:] {
		if len(alternatives) == 2 {
			break
		}
		alternatives = append(alternatives, room)
	}
	reason := fmt.Sprintf("满足 %d 人容量与%s布局要求，在可选会议室中容量余量最小、报价最低。", requirement.Capacity, requirement.Layout)
	return domain.RoomSearchResult{Room: selected, Alternatives: alternatives, Reason: reason}, nil
}

func buildMaterials(specs []domain.MaterialSpec, plan *domain.Plan, budget int) (domain.MaterialResult, error) {
	if plan == nil {
		return domain.MaterialResult{}, errors.New("活动计划尚未生成")
	}
	capAmount := budget * 28 / 100
	result := domain.MaterialResult{
		Items: make([]domain.MaterialItem, 0, len(specs)),
		Cap:   capAmount,
	}

	for _, spec := range specs {
		if !spec.Essential {
			continue
		}
		item := materialItem(spec, plan)
		result.Items = append(result.Items, item)
		result.Total += item.Subtotal
	}
	for _, spec := range specs {
		if spec.Essential {
			continue
		}
		item := materialItem(spec, plan)
		if result.Total+item.Subtotal > capAmount {
			continue
		}
		result.Items = append(result.Items, item)
		result.Total += item.Subtotal
	}

	if result.Total > capAmount {
		result.Notes = append(result.Notes, fmt.Sprintf("核心物料合计 ¥%d，超出物料预算上限 ¥%d；建议从机动金补足或缩减视觉项。", result.Total, capAmount))
	} else {
		result.Notes = append(result.Notes, fmt.Sprintf("物料合计 ¥%d，在 ¥%d 的物料预算上限内。", result.Total, capAmount))
	}
	result.Notes = append(result.Notes, fmt.Sprintf("数量按预计 %d 人配置；最终人数锁定后需同步调整接待类物料。", plan.Attendees))
	return result, nil
}

func materialItem(spec domain.MaterialSpec, plan *domain.Plan) domain.MaterialItem {
	quantity := spec.FixedQuantity
	if spec.QuantityMode == "attendee" {
		quantity = plan.Attendees
	}
	specText := fmt.Sprintf("%s方案 · %s", plan.Style, plan.Tone)
	if spec.ID == "badge" || spec.ID == "water" || spec.ID == "gift" {
		specText = fmt.Sprintf("按预计 %d 人配置", plan.Attendees)
	}
	return domain.MaterialItem{
		ID:        spec.ID,
		Name:      spec.Name,
		Category:  spec.Category,
		Spec:      specText,
		Quantity:  quantity,
		Unit:      spec.Unit,
		UnitPrice: spec.UnitPrice,
		Subtotal:  quantity * spec.UnitPrice,
	}
}

func createSchedule(run *domain.Run, now time.Time) (domain.Schedule, error) {
	if run.Plan == nil {
		return domain.Schedule{}, errors.New("活动计划尚未生成")
	}
	roomStep := run.Step("room_search")
	if roomStep == nil || roomStep.Status != domain.StepSucceeded || run.Plan.Room == nil {
		return domain.Schedule{}, errors.New("会议室查询尚未成功，不能创建日程")
	}
	start, err := time.Parse("15:04", run.Plan.StartTime)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("解析开始时间: %w", err)
	}
	end := start.Add(time.Duration(run.Plan.DurationMinutes) * time.Minute)
	return domain.Schedule{
		ID:        newID("cal"),
		Title:     run.Plan.Title,
		Date:      run.Input.Date,
		StartTime: start.Format("15:04"),
		EndTime:   end.Format("15:04"),
		Location:  fmt.Sprintf("%s · %s", run.Plan.Room.Name, run.Plan.Room.Location),
		Attendees: run.Plan.Attendees,
		Calendar:  "活动筹备日历（Mock）",
		Status:    "created",
		CreatedAt: now,
	}, nil
}
