package player_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
)

func TestMissingPrivateStakesRepairedWithoutRewritingAnswers(t *testing.T) {
	e := engine(t)
	v := e.View()
	c, err := (player.Fake{}).Act(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err = json.Unmarshal([]byte(content(c)), &raw); err != nil {
		t.Fatal(err)
	}
	character := raw["character"].(map[string]any)
	delete(character, "goal")
	delete(character, "boundary")
	first, _ := json.Marshal(raw)
	calls := 0
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
		calls++
		if calls == 1 {
			return llm.Result{Content: string(first)}, nil
		}
		return llm.Result{Content: content(c)}, nil
	})}
	got, err := m.Act(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || got.Character.Goal != c.Character.Goal || got.Character.Boundary != c.Character.Boundary {
		t.Fatal("missing stakes not repaired")
	}
	got.ID = "accepted"
	if _, err = e.Apply(got); err != nil {
		t.Fatal(err)
	}
}

func TestReplyKeepsQuestionerSeparateFromPrivateIdentity(t *testing.T) {
	e := engine(t)
	for e.View().Phase == game.Setup {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = c.PlayerID
		c.Character.Goal = "ONLY_" + c.PlayerID + "_GOAL"
		c.Character.Boundary = "ONLY_" + c.PlayerID + "_BOUNDARY"
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	owner := e.View().PlayerID
	c, _ := (player.Fake{}).Act(context.Background(), e.View())
	c.ID = "answer"
	c.Text = "我拿著星盤。"
	c.PublicEntities = []game.EntityMention{{Name: "星盤", Kind: "object", PlayerID: owner, Relation: "拿著", Evidence: c.Text, SourceRevision: c.Revision}}
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	questioner := e.View().PlayerID
	c, _ = (player.Fake{}).Act(context.Background(), e.View())
	c.ID = "ask"
	c.Text = "星盤要怎麼帶走？"
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	v := e.View()
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
		var input struct {
			Questioner struct {
				ID string `json:"id"`
			} `json:"questioner"`
			Anchor struct {
				ID   string `json:"player_id"`
				Goal string `json:"private_goal"`
			} `json:"identity_anchor"`
			Ledger []game.PublicEntity `json:"public_entity_ledger"`
			Target struct {
				ID string `json:"player_id"`
			} `json:"follow_up_target"`
		}
		if err := json.Unmarshal([]byte(r.Messages[1].Content), &input); err != nil {
			t.Fatal(err)
		}
		if input.Questioner.ID != questioner || input.Target.ID != owner || input.Anchor.ID != owner || input.Anchor.Goal != "ONLY_"+owner+"_GOAL" {
			t.Fatal("mixed questioner and owner", input)
		}
		for _, p := range e.Snapshot().Players {
			if p.ID != owner && strings.Contains(r.Messages[1].Content, "ONLY_"+p.ID) {
				t.Fatal("foreign stakes leaked")
			}
		}
		if len(input.Ledger) == 0 || input.Ledger[len(input.Ledger)-1].PlayerID != owner {
			t.Fatal("entity association lost")
		}
		if strings.Index(r.Messages[1].Content, "\"identity_anchor\"") < strings.Index(r.Messages[1].Content, "\"accepted_story\"") {
			t.Fatal("private identity must follow public transcript")
		}
		out, _ := (player.Fake{}).Act(context.Background(), v)
		return llm.Result{Content: content(out)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidOptionalCitationIsDroppedWithoutRegeneratingSpeech(t *testing.T) {
	e := engine(t)
	for e.View().Phase == game.Setup {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = c.PlayerID
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	c.Text = "我拿著星盤。"
	var raw map[string]any
	if err := json.Unmarshal([]byte(content(c)), &raw); err != nil {
		t.Fatal(err)
	}
	good := game.EntityMention{Name: "星盤", Kind: "object", PlayerID: v.PlayerID, Relation: "拿著", Evidence: c.Text, SourceRevision: v.Revision}
	bad := good
	bad.SourceRevision = 0
	raw["entity_mentions"] = []game.EntityMention{good, bad}
	encoded, _ := json.Marshal(raw)
	calls, warnings := 0, 0
	var rejected []player.TraceEvent
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Trace: func(e player.TraceEvent) {
		if e.Kind == "memory_rejection" {
			rejected = append(rejected, e)
		}
	}, OnMemoryWarning: func(string) { warnings++ }, Client: generator(func(_ context.Context, _ llm.Request) (llm.Result, error) {
		calls++
		return llm.Result{Content: string(encoded)}, nil
	})}
	got, err := m.Act(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || warnings != 1 || len(got.PublicEntities) != 1 || got.Text != c.Text {
		t.Fatal("citation failure altered speech or triggered another call")
	}
	if len(rejected) != 1 || rejected[0].Code != "non_public_source" || rejected[0].Invocation == 0 || rejected[0].Command.PublicEntities[0] != bad {
		t.Fatal("missing per-mention diagnostic", rejected)
	}
	got.ID = "kept"
	if _, err = e.Apply(got); err != nil {
		t.Fatal(err)
	}
}
