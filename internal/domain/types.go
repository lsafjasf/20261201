package domain

import "time"

const (
	RunPlanning             = "planning"
	RunRunning              = "running"
	RunAwaitingConfirmation = "awaiting_confirmation"
	RunActionRequired       = "action_required"
	RunCompleted            = "completed"
)

const (
	StepPending              = "pending"
	StepRunning              = "running"
	StepSucceeded            = "succeeded"
	StepFailed               = "failed"
	StepAwaitingConfirmation = "awaiting_confirmation"
)

type PlanInput struct {
	Theme           string `json:"theme"`
	Date            string `json:"date"`
	Budget          int    `json:"budget"`
	SimulateFailure bool   `json:"simulate_failure,omitempty"`
}

type AgendaItem struct {
	Time   string `json:"time"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type BudgetLine struct {
	Category string `json:"category"`
	Amount   int    `json:"amount"`
	Percent  int    `json:"percent"`
	Note     string `json:"note"`
}

type RoomRequirements struct {
	Capacity  int      `json:"capacity"`
	Layout    string   `json:"layout"`
	Equipment []string `json:"equipment"`
}

type Plan struct {
	Title            string           `json:"title"`
	Summary          string           `json:"summary"`
	Style            string           `json:"style"`
	Tone             string           `json:"tone"`
	Attendees        int              `json:"attendees"`
	StartTime        string           `json:"start_time"`
	DurationMinutes  int              `json:"duration_minutes"`
	Objectives       []string         `json:"objectives"`
	Agenda           []AgendaItem     `json:"agenda"`
	BudgetBreakdown  []BudgetLine     `json:"budget_breakdown"`
	RoomRequirements RoomRequirements `json:"room_requirements"`
	Room             *Room            `json:"room,omitempty"`
	Notes            []string         `json:"notes"`
}

type Room struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Capacity  int      `json:"capacity"`
	Location  string   `json:"location"`
	Price     int      `json:"price"`
	Layout    string   `json:"layout"`
	Equipment []string `json:"equipment"`
	Accent    string   `json:"accent"`
}

type RoomSearchResult struct {
	Room         Room   `json:"room"`
	Alternatives []Room `json:"alternatives"`
	Reason       string `json:"reason"`
}

type MaterialSpec struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	Unit          string `json:"unit"`
	UnitPrice     int    `json:"unit_price"`
	QuantityMode  string `json:"quantity_mode"`
	FixedQuantity int    `json:"fixed_quantity"`
	Essential     bool   `json:"essential"`
}

type MaterialItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Spec      string `json:"spec"`
	Quantity  int    `json:"quantity"`
	Unit      string `json:"unit"`
	UnitPrice int    `json:"unit_price"`
	Subtotal  int    `json:"subtotal"`
}

type MaterialResult struct {
	Items []MaterialItem `json:"items"`
	Total int            `json:"total"`
	Cap   int            `json:"cap"`
	Notes []string       `json:"notes"`
}

type Schedule struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Date      string    `json:"date"`
	StartTime string    `json:"start_time"`
	EndTime   string    `json:"end_time"`
	Location  string    `json:"location"`
	Attendees int       `json:"attendees"`
	Calendar  string    `json:"calendar"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Step struct {
	Key                  string     `json:"key"`
	Label                string     `json:"label"`
	Tool                 string     `json:"tool"`
	Description          string     `json:"description"`
	Status               string     `json:"status"`
	Attempts             int        `json:"attempts"`
	RequiresConfirmation bool       `json:"requires_confirmation"`
	Input                any        `json:"input,omitempty"`
	Output               any        `json:"output,omitempty"`
	Error                string     `json:"error,omitempty"`
	ResultSummary        string     `json:"result_summary,omitempty"`
	StartedAt            *time.Time `json:"started_at,omitempty"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
}

type ToolCall struct {
	ID         string    `json:"id"`
	StepKey    string    `json:"step_key"`
	Tool       string    `json:"tool"`
	Attempt    int       `json:"attempt"`
	Status     string    `json:"status"`
	Input      any       `json:"input,omitempty"`
	Output     any       `json:"output,omitempty"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
}

type AuditEvent struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Title   string    `json:"title"`
	Detail  string    `json:"detail"`
	StepKey string    `json:"step_key,omitempty"`
	Data    any       `json:"data,omitempty"`
}

type Run struct {
	ID          string       `json:"id"`
	Status      string       `json:"status"`
	Input       PlanInput    `json:"input"`
	Plan        *Plan        `json:"plan,omitempty"`
	Steps       []*Step      `json:"steps"`
	ToolCalls   []ToolCall   `json:"tool_calls"`
	Audit       []AuditEvent `json:"audit"`
	Schedule    *Schedule    `json:"schedule,omitempty"`
	ConfirmedAt *time.Time   `json:"confirmed_at,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

func (r *Run) Step(key string) *Step {
	for _, step := range r.Steps {
		if step.Key == key {
			return step
		}
	}
	return nil
}

func (r *Run) ReadyToConfirm() bool {
	if r.Status != RunAwaitingConfirmation || r.ConfirmedAt != nil {
		return false
	}
	room := r.Step("room_search")
	materials := r.Step("materials")
	schedule := r.Step("schedule")
	return room != nil && room.Status == StepSucceeded &&
		materials != nil && materials.Status == StepSucceeded &&
		schedule != nil && schedule.Status == StepAwaitingConfirmation
}
