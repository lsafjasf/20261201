package store

import (
	"sort"
	"time"
)

// UpsertDocument creates a document or creates a new version when the same
// filename is uploaded again. The build callback receives the final document
// ID and version so paragraphs can carry stable, version-qualified IDs.
// Paragraphs of the new version make every old-version citation stale.
func (db *DB) UpsertDocument(filename, contentType, content string,
	build func(docID string, version int) []Paragraph) (*Document, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	now := time.Now().UTC()
	var doc *Document
	for _, existing := range db.docs {
		if existing.Filename == filename {
			doc = existing
			break
		}
	}

	if doc == nil {
		db.docSeq++
		doc = &Document{
			ID:         nextID("doc", db.docSeq),
			Filename:   filename,
			UploadedAt: now,
		}
		db.docs[doc.ID] = doc
	}

	doc.Filename = filename
	doc.ContentType = contentType
	doc.Version++
	doc.Content = content
	doc.Paragraphs = build(doc.ID, doc.Version)
	doc.UpdatedAt = now
	if err := db.flushLocked(); err != nil {
		return nil, err
	}
	return doc, nil
}

// DeleteDocument removes a document and flushes the JSON database.
func (db *DB) DeleteDocument(id string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if _, ok := db.docs[id]; !ok {
		return ErrNotFound
	}
	delete(db.docs, id)
	return db.flushLocked()
}

// Resolve checks every citation against the current document version and
// marks stale ones. A citation is stale when the document is gone, its
// version moved on, or the paragraph no longer exists at the same index.
func (db *DB) Resolve(citations []Citation) []Citation {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]Citation, len(citations))
	for i, c := range citations {
		doc, ok := db.docs[c.DocumentID]
		switch {
		case !ok:
			c.Expired = true
		case doc.Version != c.Version:
			c.Expired = true
		case c.ParagraphID == "" || c.Index < 0 || c.Index >= len(doc.Paragraphs):
			c.Expired = true
		case doc.Paragraphs[c.Index].ID != c.ParagraphID:
			c.Expired = true
		}
		c.Filename = docFilename(doc, c.Filename)
		out[i] = c
	}
	return out
}

func docFilename(doc *Document, fallback string) string {
	if doc != nil {
		return doc.Filename
	}
	return fallback
}

// CreateSession opens a new conversation.
func (db *DB) CreateSession(firstQuestion string) (*Session, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.sessSeq++
	now := time.Now().UTC()
	s := &Session{
		ID:        nextID("sess", db.sessSeq),
		Title:     truncateTitle(firstQuestion),
		Messages:  []Message{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	db.sessions[s.ID] = s
	if err := db.flushLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// GetSession returns one conversation.
func (db *DB) GetSession(id string) (*Session, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	s, ok := db.sessions[id]
	if !ok {
		return nil, ErrNotFound
	}
	return s, nil
}

// ListSessions returns conversations newest first.
func (db *DB) ListSessions() []*Session {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*Session, 0, len(db.sessions))
	for _, s := range db.sessions {
		out = append(out, s)
	}
	sortByUpdated(out)
	return out
}

// AppendMessage stores one chat turn and resolves citation freshness.
func (db *DB) AppendMessage(sessionID string, msg Message) (*Message, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	s, ok := db.sessions[sessionID]
	if !ok {
		return nil, ErrNotFound
	}
	if len(msg.Citations) > 0 {
		msg.Citations = db.resolveLocked(msg.Citations)
	}
	msg.CreatedAt = time.Now().UTC()
	s.Messages = append(s.Messages, msg)
	s.UpdatedAt = msg.CreatedAt
	if err := db.flushLocked(); err != nil {
		return nil, err
	}
	return &s.Messages[len(s.Messages)-1], nil
}

func (db *DB) resolveLocked(citations []Citation) []Citation {
	out := make([]Citation, len(citations))
	for i, c := range citations {
		doc, ok := db.docs[c.DocumentID]
		switch {
		case !ok, doc.Version != c.Version,
			c.Index < 0, c.Index >= len(doc.Paragraphs),
			doc.Paragraphs[c.Index].ID != c.ParagraphID:
			c.Expired = true
		}
		out[i] = c
	}
	return out
}

// RefreshStaleCitations re-checks every stored answer after document changes
// so the UI can show outdated reference markers immediately.
func (db *DB) RefreshStaleCitations() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, s := range db.sessions {
		for i := range s.Messages {
			if len(s.Messages[i].Citations) == 0 {
				continue
			}
			s.Messages[i].Citations = db.resolveLocked(s.Messages[i].Citations)
		}
	}
	return db.flushLocked()
}

func sortByUpdated(sessions []*Session) {
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
}
