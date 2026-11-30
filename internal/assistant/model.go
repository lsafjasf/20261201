package assistant

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"eventprep/internal/domain"
)

type stylePreset struct {
	Name       string
	Tone       string
	Palette    string
	Layout     string
	Equipment  []string
	Experience string
}

func generatePlan(input domain.PlanInput) *domain.Plan {
	preset := pickStyle(input.Theme)
	attendees := suggestAttendees(input.Budget)
	budgetLines := buildBudget(input.Budget)
	date, _ := time.Parse("2006-01-02", input.Date)

	return &domain.Plan{
		Title:           input.Theme,
		Summary:         fmt.Sprintf("围绕「%s」打造一场%s活动，面向约 %d 位参与者。整体采用%s，以清晰的节奏串联内容、交流与行动收束。", input.Theme, preset.Name, attendees, preset.Palette),
		Style:           preset.Name,
		Tone:            preset.Tone,
		Attendees:       attendees,
		StartTime:       "14:00",
		DurationMinutes: 150,
		Objectives: []string{
			fmt.Sprintf("清晰传递「%s」的核心信息与年度重点", input.Theme),
			"为参与者创造至少两轮高质量交流与反馈机会",
			"在活动结束后 48 小时内形成可追踪的行动清单",
		},
		Agenda: []domain.AgendaItem{
			{Time: "13:30", Title: "签到与自由交流", Detail: "领取胸牌与会议手册，播放氛围音乐"},
			{Time: "14:00", Title: "开场与主题导入", Detail: "主持人介绍活动目标与当日议程"},
			{Time: "14:15", Title: "核心内容分享", Detail: "围绕活动主题进行 35 分钟主分享"},
			{Time: "14:55", Title: "茶歇与互动", Detail: "补给茶歇，完成一面墙式轻互动"},
			{Time: "15:20", Title: "圆桌讨论", Detail: "分组讨论关键议题并汇总观点"},
			{Time: "16:05", Title: "收束与行动倡议", Detail: "回应现场问题，明确后续行动"},
			{Time: "16:30", Title: "自由交流", Detail: fmt.Sprintf("%s 场次预计结束", date.Format("01 月 02 日"))},
		},
		BudgetBreakdown: budgetLines,
		RoomRequirements: domain.RoomRequirements{
			Capacity:  attendees,
			Layout:    preset.Layout,
			Equipment: preset.Equipment,
		},
		Notes: []string{
			fmt.Sprintf("视觉建议：%s；体验关键词：%s。", preset.Palette, preset.Experience),
			"建议在活动前 48 小时锁定最终人数，并同步签到表与物料数量。",
			"预算中的机动金用于临时增补、设备延长与不可预见支出。",
		},
	}
}

func pickStyle(theme string) stylePreset {
	lower := strings.ToLower(theme)
	switch {
	case containsAny(lower, "发布", "新品", "上市", "科技", "产品", "launch"):
		return stylePreset{
			Name:       "科技叙事型发布",
			Tone:       "理性、清晰、有节奏",
			Palette:    "深青 + 银灰，强调信息层级与未来感",
			Layout:     "剧院式",
			Equipment:  []string{"LED 屏", "无线麦克风", "舞台灯", "视频会议"},
			Experience: "快速进入重点，演示与对话交替",
		}
	case containsAny(lower, "年会", "周年", "庆典", "答谢", "颁奖"):
		return stylePreset{
			Name:       "质感庆典",
			Tone:       "温暖、有仪式感",
			Palette:    "墨绿 + 鎏金，强调纪念感与舞台聚光",
			Layout:     "宴会式",
			Equipment:  []string{"LED 屏", "专业音响", "舞台灯", "无线麦克风"},
			Experience: "仪式段落与轻松社交并重",
		}
	case containsAny(lower, "培训", "工作坊", "共创", "沙龙", "workshop"):
		return stylePreset{
			Name:       "共创工作坊",
			Tone:       "开放、专注、松弛",
			Palette:    "松绿 + 米白，强调可书写的留白与自然材质",
			Layout:     "岛式",
			Equipment:  []string{"移动白板", "无线麦克风", "投影", "视频会议"},
			Experience: "短输入、多练习、及时产出",
		}
	case containsAny(lower, "派对", "聚会", "音乐", "晚宴", "party"):
		return stylePreset{
			Name:       "轻社交聚会",
			Tone:       "轻快、自在、有温度",
			Palette:    "陶土橙 + 奶油，强调暖光与松弛社交",
			Layout:     "酒会式",
			Equipment:  []string{"音响套装", "氛围灯", "无线麦克风", "移动舞台"},
			Experience: "低门槛互动与自由流动的交流",
		}
	default:
		return stylePreset{
			Name:       "现代会务",
			Tone:       "克制、友好、聚焦",
			Palette:    "森林绿 + 暖沙，强调内容与人的连接",
			Layout:     "剧院式",
			Equipment:  []string{"显示屏", "无线麦克风", "音响", "视频会议"},
			Experience: "信息清楚、交流自然、收束明确",
		}
	}
}

func suggestAttendees(budget int) int {
	switch {
	case budget < 8000:
		return 20
	case budget < 16000:
		return 36
	case budget < 32000:
		return 50
	case budget < 60000:
		return 60
	default:
		return 100
	}
}

func buildBudget(budget int) []domain.BudgetLine {
	venue := budget * 38 / 100
	materials := budget * 24 / 100
	catering := budget * 23 / 100
	reserve := budget - venue - materials - catering
	return []domain.BudgetLine{
		{Category: "场地", Amount: venue, Percent: 38, Note: "会议室、基础设备与现场服务"},
		{Category: "物料", Amount: materials, Percent: 24, Note: "视觉、导视、接待与会务用品"},
		{Category: "餐饮", Amount: catering, Percent: 23, Note: "茶歇、饮用水与临时补给"},
		{Category: "机动", Amount: reserve, Percent: 15, Note: "临时增补与不可预见项"},
	}
}

func validateInput(input domain.PlanInput) error {
	themeLen := utf8.RuneCountInString(strings.TrimSpace(input.Theme))
	if themeLen < 2 || themeLen > 80 {
		return validationError("活动主题需为 2–80 个字符")
	}
	if _, err := time.Parse("2006-01-02", input.Date); err != nil {
		return validationError("请选择有效的活动日期")
	}
	if input.Budget < 1000 || input.Budget > 10000000 {
		return validationError("预算需在 ¥1,000 至 ¥10,000,000 之间")
	}
	return nil
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
