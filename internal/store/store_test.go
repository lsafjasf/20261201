package store

import "testing"

func TestUpsertVersionsAndCitationExpiry(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	build := func(id string, version int) []Paragraph {
		return []Paragraph{{ID: id + "_p0", Index: 0, Text: "年假 5 天"}}
	}
	doc, err := db.UpsertDocument("a.md", "text/plain", "年假 5 天", build)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if doc.Version != 1 {
		t.Fatalf("first version = %d", doc.Version)
	}

	citation := Citation{
		DocumentID: doc.ID, Filename: "a.md", Version: 1,
		ParagraphID: doc.ID + "_p0", Index: 0,
	}
	if got := db.Resolve([]Citation{citation}); got[0].Expired {
		t.Fatal("fresh citation must not be expired")
	}

	doc2, err := db.UpsertDocument("a.md", "text/plain", "年假 10 天",
		func(id string, version int) []Paragraph {
			return []Paragraph{{ID: id + "_p0", Index: 0, Text: "年假 10 天"}}
		})
	if err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	if doc2.Version != 2 || doc2.ID != doc.ID {
		t.Fatalf("same filename should bump version on the same document: %+v", doc2)
	}
	if got := db.Resolve([]Citation{citation}); !got[0].Expired {
		t.Fatal("citation against v1 must expire after v2 upload")
	}
}

func TestSessionPersistence(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sess, err := db.CreateSession("第一个问题")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := db.AppendMessage(sess.ID, Message{Role: "user", Text: "第一个问题"}); err != nil {
		t.Fatalf("append: %v", err)
	}

	db2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := db2.GetSession(sess.ID)
	if err != nil {
		t.Fatalf("get session after reopen: %v", err)
	}
	if len(got.Messages) != 1 || got.Messages[0].Text != "第一个问题" {
		t.Fatalf("session did not persist: %+v", got)
	}
}
