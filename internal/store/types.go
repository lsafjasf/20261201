package store

import "time"

// Message 是工单对话历史中的一条消息。
type Message struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	Author    string    `json:"author"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
}

// Ticket 是客服工单及其对话上下文。
type Ticket struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Customer  string    `json:"customer"`
	Category  string    `json:"category"`
	Priority  string    `json:"priority"`
	Status    string    `json:"status"`
	Assignee  string    `json:"assignee"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HandoverDraft 是根据对话历史生成的交接说明正文。
type HandoverDraft struct {
	Summary     string   `json:"summary"`
	Risks       []string `json:"risks"`
	Commitments []string `json:"commitments"`
	NextActions []string `json:"nextActions"`
}

// Revision 记录交接说明的每次修改，保留修改痕迹。
type Revision struct {
	At     time.Time     `json:"at"`
	Editor string        `json:"editor"`
	Action string        `json:"action"`
	Draft  HandoverDraft `json:"draft"`
	Note   string        `json:"note,omitempty"`
}

// Handover 是升级工单交接记录。
type Handover struct {
	ID            string        `json:"id"`
	TicketID      string        `json:"ticketId"`
	TicketSubject string        `json:"ticketSubject"`
	Customer      string        `json:"customer"`
	Priority      string        `json:"priority"`
	Category      string        `json:"category"`
	FromAgent     string        `json:"fromAgent"`
	ToAgent       string        `json:"toAgent"`
	Reason        string        `json:"reason"`
	Status        string        `json:"status"`
	Draft         HandoverDraft `json:"draft"`
	Revisions     []Revision    `json:"revisions"`
	CreatedAt     time.Time     `json:"createdAt"`
	AcceptedAt    *time.Time    `json:"acceptedAt,omitempty"`
}

// DB 是 JSON 文件持久化的整体结构。
type DB struct {
	Tickets   []*Ticket   `json:"tickets"`
	Handovers []*Handover `json:"handovers"`
	SeqTicket int         `json:"seqTicket"`
	SeqHand   int         `json:"seqHandover"`
}
