package game_test

import (
	"strings"
	"testing"

	"katha/internal/game"
)

func TestMemoryDiagnosticReasonsAndValidRelationships(t *testing.T) {
	e := newEngine(t, fixture(t), 1)
	setup(t, e)
	c := fakePlayer(e.View())
	c.Text = "阿澈是我弟弟，我答應照顧船長的孩子。我一直替船長保管這張舊海圖。"
	base := game.EntityMention{Name: "阿澈", Kind: "person", PlayerID: c.PlayerID, Relation: "弟弟", Evidence: "阿澈是我弟弟", SourceRevision: c.Revision}
	for _, mention := range []game.EntityMention{
		base,
		{Name: "船長", Kind: "person", PlayerID: c.PlayerID, Relation: "答應照顧", Evidence: "我答應照顧船長的孩子", SourceRevision: c.Revision},
		{Name: "舊海圖", Kind: "object", PlayerID: c.PlayerID, Relation: "一直替船長保管", Evidence: "我一直替船長保管這張舊海圖", SourceRevision: c.Revision},
	} {
		c.PublicEntities = []game.EntityMention{mention}
		if err := game.ValidateMemory(c, e.Snapshot()); err != nil {
			t.Fatal("valid relation rejected", err)
		}
	}
	for _, tc := range []struct {
		code   string
		mutate func(*game.EntityMention)
	}{
		{"relation_not_in_evidence", func(m *game.EntityMention) { m.Relation = "兄弟關係" }},
		{"name_not_in_evidence", func(m *game.EntityMention) { m.Name = "不存在的人" }},
		{"evidence_not_in_source", func(m *game.EntityMention) { m.Evidence = "阿澈是我弟弟，我把他帶回家" }},
		{"non_public_source", func(m *game.EntityMention) { m.SourceRevision = 0 }},
		{"future_source", func(m *game.EntityMention) { m.SourceRevision++ }},
		{"unnamed_associated_player", func(m *game.EntityMention) {
			for _, p := range e.Snapshot().Players {
				if p.ID != c.PlayerID {
					m.PlayerID = p.ID
					break
				}
			}
		}},
	} {
		t.Run(tc.code, func(t *testing.T) {
			m := base
			tc.mutate(&m)
			c.PublicEntities = []game.EntityMention{m}
			err := game.ValidateMemory(c, e.Snapshot())
			if err == nil || game.MemoryErrorCode(err) != tc.code {
				t.Fatalf("want %s, got %v", tc.code, err)
			}
		})
	}
	// Keeping a long, verbatim phrase legal is deliberate: no new six-character cap.
	if len([]rune("一直替船長保管")) <= 6 || !strings.Contains(c.Text, "一直替船長保管") {
		t.Fatal("invalid long relation fixture")
	}
}
