package domain

// MaterialStatus describes whether a material is available.
type MaterialStatus string

const (
	StatusOnline  MaterialStatus = "online"
	StatusOffline MaterialStatus = "offline"
)

// Severity levels for path analysis findings.
type Severity string

const (
	SeverityError   Severity = "error"   // blocks automatic reordering
	SeverityWarning Severity = "warning" // informational, reordering still allowed
)

// IssueKind enumerates the findings produced while analyzing a path.
type IssueKind string

const (
	KindMissingPrereq IssueKind = "missing_prereq"  // prerequisite id not in catalog
	KindCycle         IssueKind = "cycle"           // prerequisite graph contains a cycle
	KindOffPathPrereq IssueKind = "off_path_prereq" // prereq exists but not in the course
	KindReplaced      IssueKind = "replaced"        // node references an outdated version
	KindOffline       IssueKind = "offline"         // node material is delisted
)

// Material is a single learning resource in the catalog.
type Material struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Type          string         `json:"type"` // video, doc, quiz, ...
	Tags          []string       `json:"tags"`
	Prerequisites []string       `json:"prerequisites"` // material ids that must be finished first
	Replaces      string         `json:"replaces,omitempty"`
	Status        MaterialStatus `json:"status"`
	ReplacementID string         `json:"replacementId,omitempty"` // set when delisted
	UpdatedAt     string         `json:"updatedAt"`
}

// CourseVersion is one revision of a course.
type CourseVersion struct {
	Version     string   `json:"version"`
	MaterialIDs []string `json:"materialIds"`
	Note        string   `json:"note,omitempty"`
}

// Course groups the versions of a learning path.
type Course struct {
	ID       string                   `json:"id"`
	Name     string                   `json:"name"`
	Versions map[string]CourseVersion `json:"versions"`
}

// Completion records that a learner finished a material.
type Completion struct {
	MaterialID  string `json:"materialId"`
	Title       string `json:"title"`
	CompletedAt string `json:"completedAt"`
	CarriedOver bool   `json:"carriedOver,omitempty"`
}

// LearnerEnrollment stores progress against a specific course version.
type LearnerEnrollment struct {
	CourseID    string                `json:"courseId"`
	Version     string                `json:"version"`
	Completions map[string]Completion `json:"completions"` // keyed by material id
}

// Learner is a student account.
type Learner struct {
	ID          string                       `json:"id"`
	Name        string                       `json:"name"`
	Enrollments map[string]LearnerEnrollment `json:"enrollments"` // keyed by course id
}

// Issue is a single finding from path analysis.
type Issue struct {
	Kind       IssueKind `json:"kind"`
	Severity   Severity  `json:"severity"`
	MaterialID string    `json:"materialId,omitempty"`
	RefID      string    `json:"refId,omitempty"`
	Message    string    `json:"message"`
	Handled    bool      `json:"handled,omitempty"` // marked resolved by a human
}

// PathNode is one entry in an ordered learning path view.
type PathNode struct {
	MaterialID    string   `json:"materialId"`
	Title         string   `json:"title"`
	Type          string   `json:"type"`
	Status        string   `json:"status"`
	Prerequisites []string `json:"prerequisites"`
	EffectiveID   string   `json:"effectiveId,omitempty"` // replacement used instead
	Completed     bool     `json:"completed"`
	CarriedOver   bool     `json:"carriedOver,omitempty"`
	Suggestions   []string `json:"suggestions,omitempty"`
}

// PathView is the result of analyzing and ordering a course version.
type PathView struct {
	CourseID   string     `json:"courseId"`
	Version    string     `json:"version"`
	OrderedIDs []string   `json:"orderedIds"`
	Nodes      []PathNode `json:"nodes"`
	Issues     []Issue    `json:"issues"`
	Conflict   bool       `json:"conflict"` // true => original path retained, needs human action
}

// DB is the on-disk JSON layout.
type DB struct {
	Materials map[string]Material `json:"materials"`
	Courses   map[string]Course   `json:"courses"`
	Learners  map[string]Learner  `json:"learners"`
}

func NewDB() *DB {
	return &DB{
		Materials: map[string]Material{},
		Courses:   map[string]Course{},
		Learners:  map[string]Learner{},
	}
}
