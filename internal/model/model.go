package model

// Group kinds.
const (
	KindTopic     = "topic"     // stable, confirmed topic group
	KindCandidate = "candidate" // created when a question cannot be stably classified
)

// Question is a single FAQ entry. Assignments are never changed by later
// imports, which is what keeps manual merge/split operations stable.
type Question struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	TextHash string `json:"textHash"`
	GroupID  string `json:"groupId"`
	Batch    int    `json:"batch"` // import batch number that introduced this question
}

// Group is a topic or candidate cluster of questions.
type Group struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	NameManual  bool     `json:"nameManual"` // true once a human renamed it; auto-naming never touches it again
	QuestionIDs []string `json:"questionIds"`
	CreatedAt   string   `json:"createdAt"`
}

// State is the full persisted clustering state.
type State struct {
	Version   int                  `json:"version"`
	Batch     int                  `json:"batch"` // number of successful imports so far
	NextGroup int                  `json:"nextGroup"`
	Questions map[string]*Question `json:"questions"`
	Groups    map[string]*Group    `json:"groups"`
	UpdatedAt string               `json:"updatedAt"`
}

// NewState returns an empty initial state.
func NewState() *State {
	return &State{
		Version:   0,
		NextGroup: 1,
		Questions: map[string]*Question{},
		Groups:    map[string]*Group{},
	}
}

// HistoryEntry describes one committed mutation.
type HistoryEntry struct {
	Version int    `json:"version"`
	At      string `json:"at"`
	Action  string `json:"action"`
	Detail  string `json:"detail"`
}
