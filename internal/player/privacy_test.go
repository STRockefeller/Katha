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
	"katha/internal/scenario"
)

func TestPrivateSetupIsolationAndFollowUpTarget(t *testing.T) {
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	probability := 1.0
	s.Play = &game.PlayOptions{FollowUpProbability: &probability}
	s.Roles[0].PublicEntities = nil
	s.Roles[2].PublicEntities = nil
	for i := range s.Roles {
		s.Roles[i].Name = "Name-" + []string{"a", "b", "c"}[i]
	}
	s.Roles[0].Title = "PRIVATE_A_ROLE"
	s.Roles[2].Title = "PRIVATE_C_ROLE"
	s.Roles[0].Background = "PRIVATE_A_BACKGROUND"
	s.Roles[2].Background = "PRIVATE_C_BACKGROUND"
	s.Roles[0].PublicFacts = "PUBLIC_A_APPEARANCE_JOB"
	s.Roles[2].PublicFacts = "PUBLIC_C_APPEARANCE_JOB"
	s.Roles[0].Prompts[0] = "PRIVATE_A_PROMPT"
	s.Roles[2].Prompts[0] = "PRIVATE_C_PROMPT"
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	for i := range ps {
		ps[i].Persona = game.Persona{ID: ps[i].ID, Title: "PRIVATE_" + ps[i].ID + "_STYLE", Description: "PRIVATE_" + ps[i].ID + "_TRAITS"}
	}
	var e *game.Engine
	for seed := int64(0); seed < 100; seed++ {
		candidate, err := game.New(s, ps, seed)
		if err != nil {
			t.Fatal(err)
		}
		order := candidate.Snapshot().TurnOrder
		if order[0] == 0 && order[1] == 1 {
			e = candidate
			break
		}
	}
	if e == nil {
		t.Fatal("no test order found")
	}
	for e.View().Phase == game.Setup {
		v := e.View()
		c := game.Command{ID: fmt.Sprint(v.Revision), Revision: v.Revision, PlayerID: v.PlayerID, Action: game.CreateCharacter, Character: game.Character{Name: "Name-" + v.PlayerID, Goal: "PRIVATE_" + v.PlayerID + "_GOAL", Boundary: "PRIVATE_" + v.PlayerID + "_BOUNDARY"}}
		for range v.Role.Prompts {
			c.Character.Answers = append(c.Character.Answers, "PRIVATE_"+v.PlayerID+"_ANSWER")
		}
		if _, err = e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	v := e.View()
	public := "船長曾答應讓我成為副手，卻另有接班人。"
	if _, err = e.Apply(game.Command{ID: "public", Revision: v.Revision, PlayerID: v.PlayerID, Action: game.AnswerQuestion, Text: public}); err != nil {
		t.Fatal(err)
	}
	v = e.View()
	if v.PlayerID != "b" || v.Phase != game.FollowUp {
		t.Fatal("wrong test target")
	}
	previous := llm.Perspective{PlayerID: "b", Core: "ONLY_B_CORE_VIEW", Players: []llm.Opinion{{PlayerID: "a", Opinion: "ONLY_B_VIEW_A"}, {PlayerID: "c", Opinion: "尚不認識"}}}
	updated := false
	m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), OwnPerspective: previous,
		UpdatePerspective: func(p llm.Perspective) {
			updated = p.PlayerID == "b" && p.ThroughRevision == v.Revision && p.Core == "我開始懷疑船長的承諾"
		},
		Client: generator(func(ctx context.Context, r llm.Request) (llm.Result, error) {
			input := r.Messages[1].Content
			for _, secret := range []string{"PRIVATE_a_GOAL", "PRIVATE_c_GOAL", "PRIVATE_a_BOUNDARY", "PRIVATE_c_BOUNDARY", "PRIVATE_a_ANSWER", "PRIVATE_c_ANSWER", "PRIVATE_A_ROLE", "PRIVATE_C_ROLE", "PRIVATE_A_BACKGROUND", "PRIVATE_C_BACKGROUND", "PRIVATE_a_TRAITS", "PRIVATE_c_TRAITS", "PRIVATE_A_PROMPT", "PRIVATE_C_PROMPT"} {
				if strings.Contains(input, secret) {
					t.Fatalf("leaked %s", secret)
				}
			}
			for _, visible := range []string{"PUBLIC_A_APPEARANCE_JOB", "PUBLIC_C_APPEARANCE_JOB", "PRIVATE_b_GOAL", "PRIVATE_b_BOUNDARY", "PRIVATE_b_ANSWER", "Name-a", "Name-b", "Name-c", "ONLY_B_CORE_VIEW", "ONLY_B_VIEW_A", public, "PRIVATE_b_TRAITS"} {
				if !strings.Contains(input, visible) {
					t.Fatalf("missing %s", visible)
				}
			}
			var data struct {
				Target struct {
					PlayerID string `json:"player_id"`
					Answer   string `json:"answer"`
				} `json:"follow_up_target"`
				Records []struct {
					Action game.Action `json:"action"`
				} `json:"accepted_story"`
			}
			if err := json.Unmarshal([]byte(input), &data); err != nil {
				t.Fatal(err)
			}
			if data.Target.PlayerID != "a" || data.Target.Answer != public || len(data.Records) != 1 || data.Records[0].Action != game.AnswerQuestion {
				t.Fatal("incorrect follow-up context")
			}
			return llm.Result{Content: `{"action":"ask","text":"你打算如何面對這個承諾？","private_views":{"core":"我開始懷疑船長的承諾","players":[{"player_id":"a","opinion":"他的失望有公開發言作依據"},{"player_id":"c","opinion":"尚不熟悉"}]}}`}, nil
		})}
	if _, err = m.Act(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Fatal("private views were not refreshed")
	}
	wrongView := v
	wrongView.Role = s.Roles[0]
	if _, err = m.Act(context.Background(), wrongView); err != nil {
		t.Fatal("role must be derived from owner", err)
	}
	m.OwnPerspective.PlayerID = "c"
	if _, err = m.Act(context.Background(), v); err == nil {
		t.Fatal("accepted another player's private views")
	}
}
