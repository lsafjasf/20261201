package store

import "time"

// ConfigDoc is persisted in config.json.
type ConfigDoc struct {
	DocDir    string `json:"doc_dir"`
	ModelURL  string `json:"model_url"`
	Model     string `json:"model"`
	UpdatedAt string `json:"updated_at"`
}

// FileMeta is the per-file metadata kept inside an index.
type FileMeta struct {
	RelPath string    `json:"rel_path"`
	AbsPath string    `json:"abs_path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	Hash    string    `json:"hash"`
	ParaIDs []int     `json:"para_ids"`
}

// Paragraph is one retrievable text chunk with its original location.
type Paragraph struct {
	ID        int    `json:"id"`
	RelPath   string `json:"rel_path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Text      string `json:"text"`
}

// IndexDoc is persisted in index.json.
type IndexDoc struct {
	Root       string      `json:"root"`
	BuiltAt    time.Time   `json:"built_at"`
	Files      []FileMeta  `json:"files"`
	Paragraphs []Paragraph `json:"paragraphs"`
	FileCount  int         `json:"file_count"`
	ParaCount  int         `json:"para_count"`
}

// SavedSearch is one persisted retrieval record.
type SavedSearch struct {
	ID          int       `json:"id"`
	Query       string    `json:"query"`
	Keywords    []string  `json:"keywords"`
	SavedAt     time.Time `json:"saved_at"`
	ResultCount int       `json:"result_count"`
	Results     []Hit     `json:"results"`
}

// Hit is one search result as stored/displayed.
type Hit struct {
	RelPath   string  `json:"rel_path"`
	ModTime   string  `json:"mod_time"`
	StartLine int     `json:"start_line"`
	EndLine   int     `json:"end_line"`
	Score     float64 `json:"score"`
	Snippet   string  `json:"snippet"`
}

// SavedDoc is persisted in searches.json.
type SavedDoc struct {
	Items []SavedSearch `json:"items"`
	Next  int           `json:"next_id"`
}

// Progress describes a running or finished index build.
type Progress struct {
	Running   bool   `json:"running"`
	Phase     string `json:"phase"`
	Scanned   int    `json:"scanned"`
	Indexed   int    `json:"indexed"`
	Total     int    `json:"total"`
	Message   string `json:"message"`
	StartedAt string `json:"started_at"`
	EndedAt   string `json:"ended_at"`
}
