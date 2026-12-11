package player_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
)

func TestViewsOffDoesNotReadRequireOrPersistOpinions(t *testing.T) {
	e := engine(t)
	s := e.Scenario()
	off := false
	s.Play.PrivateViews = &off
	s.Play.PromptFormat = "xml"
	updated := false
	m := player.Model{Scenario: s, State: e.Snapshot(), Config: llm.DefaultConfig(), OwnPerspective: llm.Perspective{PlayerID: e.View().PlayerID, Core: "UNUSED_PRIVATE_OPINION"}, UpdatePerspective: func(llm.Perspective) { updated = true }, Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
		if strings.Contains(r.Messages[1].Content, "UNUSED_PRIVATE_OPINION") || strings.Contains(r.Messages[1].Content, "own_perspective") {
			t.Fatal("disabled thoughts sent")
		}
		if !strings.Contains(r.Messages[0].Content, "<rules>") {
			t.Fatal("XML blocks missing")
		}
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		var data map[string]any
		json.Unmarshal([]byte(content(c)), &data)
		delete(data, "private_views")
		b, _ := json.Marshal(data)
		return llm.Result{Content: string(b)}, nil
	})}
	if _, err := m.Act(context.Background(), e.View()); err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("disabled thoughts persisted")
	}
}

func TestFinaleInputUsesSamePublicCutoffForEveryPlayer(t *testing.T) {
	e := engine(t)
	for e.View().Phase != game.Finale {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = fmt.Sprint(c.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	var shared string
	for e.View().Phase != game.Finished {
		v := e.View()
		m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
			if strings.Contains(r.Messages[1].Content, "SEALED_ANSWER") {
				t.Fatal("earlier ending leaked")
			}
			var input map[string]json.RawMessage
			json.Unmarshal([]byte(r.Messages[1].Content), &input)
			public := string(input["accepted_story"]) + string(input["public_entity_ledger"])
			if shared == "" {
				shared = public
			} else if shared != public {
				t.Fatal("finale cutoff changed")
			}
			c, _ := (player.Fake{}).Act(context.Background(), v)
			c.Text = "SEALED_ANSWER_" + v.PlayerID
			return llm.Result{Content: content(c)}, nil
		})}
		c, err := m.Act(context.Background(), v)
		if err != nil {
			t.Fatal(err)
		}
		c.ID = fmt.Sprint(c.Revision)
		if _, err = e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnlyCurrentDirectiveReachesModel(t *testing.T) {
	e := engine(t)
	for e.View().Phase == game.Setup {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = fmt.Sprint(c.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	state := e.Snapshot()
	state.Narrative.Turns[1].Connection = "FUTURE_CUE_SECRET"
	v := e.View()
	m := player.Model{Scenario: e.Scenario(), State: state, Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
		for _, msg := range r.Messages {
			if strings.Contains(msg.Content, "FUTURE_CUE_SECRET") || strings.Contains(msg.Content, "\"Narrative\"") {
				t.Fatal("future plan leaked")
			}
		}
		c, _ := (player.Fake{}).Act(context.Background(), v)
		return llm.Result{Content: content(c)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}
