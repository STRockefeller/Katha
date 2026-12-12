package game_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"katha/internal/game"
	"katha/internal/scenario"
)

func fixture(t *testing.T) game.Scenario {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	probability := 1.0
	s.Play = &game.PlayOptions{FollowUpProbability: &probability}
	return s
}
func players() []game.Player {
	return []game.Player{{ID: "human", RoleID: "debtor", Human: true}, {ID: "ai-a", RoleID: "navigator"}, {ID: "ai-b", RoleID: "passenger"}}
}
func newEngine(t *testing.T, s game.Scenario, seed int64) *game.Engine {
	t.Helper()
	e, err := game.New(s, players(), seed)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// fakePlayer creates deterministic operations, with all follow-up branches.
func fakePlayer(v game.View) game.Command {
	c := game.Command{ID: fmt.Sprintf("op-%d", v.Revision), Revision: v.Revision, PlayerID: v.PlayerID, Action: v.Allowed[0], Text: "故事中的一次選擇"}
	if v.Phase == game.Setup {
		c.Text = ""
		c.Character = game.Character{Name: v.Role.Name, Answers: make([]string, len(v.Role.Prompts))}
		for i := range c.Character.Answers {
			c.Character.Answers[i] = "角色的公開背景"
		}
	}
	if v.Phase == game.FollowUp {
		c.Action = v.Allowed[v.Revision%uint64(len(v.Allowed))]
		if c.Action == game.Pass {
			c.Text = ""
		}
	}
	return c
}
func step(t *testing.T, e *game.Engine) []game.Event {
	t.Helper()
	events, err := e.Apply(fakePlayer(e.View()))
	if err != nil {
		t.Fatal(err)
	}
	return events
}
func setup(t *testing.T, e *game.Engine) {
	t.Helper()
	for e.View().Phase == game.Setup {
		step(t, e)
	}
}
func finish(t *testing.T, e *game.Engine) {
	t.Helper()
	for i := 0; i < 200 && e.View().Phase != game.Finished; i++ {
		step(t, e)
	}
	if e.View().Phase != game.Finished {
		t.Fatal("did not finish")
	}
}

func TestFixedTurnsFullGame(t *testing.T) {
	e := newEngine(t, fixture(t), 42)
	seen := map[string]bool{}
	stages := map[string]bool{}
	finals := 0
	eventKinds := map[string]bool{}
	for i := 0; i < 100 && e.View().Phase != game.Finished; i++ {
		v := e.View()
		s := e.Snapshot()
		if v.Phase == game.Answer {
			if seen[s.CardID] {
				t.Fatal("repeated card")
			}
			seen[s.CardID] = true
			stages[s.StageID] = true
		}
		if v.Phase == game.FollowUp {
			if s.Actor == s.Answerer {
				t.Fatal("self follow-up")
			}
		}
		if v.Phase == game.Finale {
			finals++
			if v.Prompt == "" {
				t.Fatal("missing final question")
			}
		}
		for _, ev := range step(t, e) {
			eventKinds[ev.Kind] = true
			if ev.Revision != e.Snapshot().Revision {
				t.Fatal("wrong event revision")
			}
		}
	}
	s := e.Snapshot()
	if s.Phase != game.Finished || s.CompletedTurns != 6 || len(seen) != 6 || len(stages) != 2 || finals != 3 {
		t.Fatalf("unexpected final state: %+v", s)
	}
	for _, kind := range []string{"operation_accepted", "card_drawn", "ending_started", "game_finished"} {
		if !eventKinds[kind] {
			t.Errorf("missing event %s", kind)
		}
	}
	for _, n := range s.FollowUpCounts {
		if n != 2 {
			t.Fatalf("unfair counts %v", s.FollowUpCounts)
		}
	}
}

func TestEndingCardAcrossSeeds(t *testing.T) {
	s := fixture(t)
	s.Ending.Mode = game.EndingCard
	s.Ending.AfterTurns = 0
	s.Ending.AfterQuestionCards = 3
	positions := map[int]bool{}
	for seed := int64(0); seed < 100; seed++ {
		e := newEngine(t, s, seed)
		deck := e.Snapshot().Deck
		pos := -1
		for i, d := range deck {
			if d.Ending {
				if pos != -1 {
					t.Fatal("multiple endings")
				}
				pos = i
			}
		}
		if pos < 3 || pos > 6 {
			t.Fatalf("ending outside suffix: %d", pos)
		}
		positions[pos] = true
		finish(t, e)
		if e.Snapshot().CompletedTurns != pos {
			t.Fatal("ending marker consumed a turn")
		}
	}
	if len(positions) != 4 {
		t.Fatalf("did not exercise all insertion positions: %v", positions)
	}
}

func TestSeedAndOrderedDeck(t *testing.T) {
	s := fixture(t)
	a, b := newEngine(t, s, 91), newEngine(t, s, 91)
	if !reflect.DeepEqual(a.Snapshot().Deck, b.Snapshot().Deck) {
		t.Fatal("seed not deterministic")
	}
	for i := range s.Stages {
		s.Stages[i].Draw = game.Ordered
	}
	e := newEngine(t, s, 77)
	var ids []string
	for _, d := range e.Snapshot().Deck {
		ids = append(ids, d.CardID)
	}
	if !slices.Equal(ids, []string{"promise", "familiar", "shore", "price", "witness", "return"}) {
		t.Fatal(ids)
	}
}

func TestFollowUpBranches(t *testing.T) {
	for _, action := range []game.Action{game.Ask, game.Pass} {
		t.Run(string(action), func(t *testing.T) {
			e := newEngine(t, fixture(t), 1)
			setup(t, e)
			step(t, e)
			before := e.Snapshot()
			c := fakePlayer(e.View())
			c.Action = action
			c.Text = "補充或問題"
			if action == game.Pass {
				c.Text = ""
			}
			if _, err := e.Apply(c); err != nil {
				t.Fatal(err)
			}
			if action == game.Ask {
				if e.View().Phase != game.Reply || e.Snapshot().Actor != before.Answerer {
					t.Fatal("question not routed to answerer")
				}
				if e.Snapshot().CompletedTurns != 0 {
					t.Fatal("question counted as turn")
				}
				step(t, e)
			}
			if e.View().Phase != game.Answer || e.Snapshot().CompletedTurns != 1 {
				t.Fatal("follow-up did not finish exactly one turn")
			}
		})
	}
}

func TestIllegalOperationsAreAtomic(t *testing.T) {
	e := newEngine(t, fixture(t), 1)
	for _, phase := range []game.Phase{game.Setup, game.Answer, game.FollowUp, game.Reply, game.Finale, game.Finished} {
		for e.View().Phase != phase {
			v := e.View()
			if v.Phase == game.Finished {
				t.Fatalf("missed %s", phase)
			}
			c := fakePlayer(v)
			if v.Phase == game.FollowUp {
				c.Action = game.Ask
				c.Text = "問題"
			}
			if _, err := e.Apply(c); err != nil {
				t.Fatal(err)
			}
		}
		before := e.Snapshot()
		c := game.Command{ID: "illegal", Revision: before.Revision, PlayerID: "intruder", Action: game.AnswerQuestion, Text: "invalid"}
		if _, err := e.Apply(c); !errors.Is(err, game.ErrIllegalOperation) {
			t.Fatal("expected illegal operation", err)
		}
		if !reflect.DeepEqual(before, e.Snapshot()) {
			t.Fatalf("invalid command mutated %s", phase)
		}
	}
}

func TestInvalidPayloadAndReplay(t *testing.T) {
	e := newEngine(t, fixture(t), 1)
	c := fakePlayer(e.View())
	bad := c
	bad.Character.Answers = nil
	if _, err := e.Apply(bad); err == nil {
		t.Fatal("missing character answers accepted")
	}
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot()
	if _, err := e.Apply(c); err == nil {
		t.Fatal("stale replay accepted")
	}
	c.Revision = before.Revision
	c.PlayerID = e.View().PlayerID
	if _, err := e.Apply(c); err == nil {
		t.Fatal("duplicate ID accepted")
	}
	if !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("replay mutated state")
	}
	setup(t, e)
	bad = fakePlayer(e.View())
	bad.Text = "  "
	if _, err := e.Apply(bad); err == nil {
		t.Fatal("blank answer accepted")
	}
	bad = fakePlayer(e.View())
	bad.Action = game.Conclude
	if _, err := e.Apply(bad); err == nil {
		t.Fatal("wrong action accepted")
	}
}

func TestOwnership(t *testing.T) {
	s := fixture(t)
	ps := players()
	e, err := game.New(s, ps, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.Roles[0].Prompts[0] = "mutated"
	s.Stages[0].Deck[0] = "mutated"
	ps[0].ID = "mutated"
	v := e.View()
	v.Role.Prompts[0] = "mutated"
	v.Allowed[0] = game.Pass
	if e.View().Role.Prompts[0] == "mutated" || e.View().PlayerID == "mutated" {
		t.Fatal("input/view alias")
	}
	actor := e.Snapshot().Actor
	c := fakePlayer(e.View())
	if _, err = e.Apply(c); err != nil {
		t.Fatal(err)
	}
	c.Character.Answers[0] = "mutated"
	snapshot := e.Snapshot()
	snapshot.Characters[actor].Answers[0] = "mutated"
	snapshot.Records[0].Character.Answers[0] = "mutated"
	snapshot.Deck[0].CardID = "mutated"
	snapshot.Players[0].ID = "mutated"
	if e.Snapshot().Characters[actor].Answers[0] == "mutated" || e.Snapshot().Records[0].Character.Answers[0] == "mutated" || e.Snapshot().Deck[0].CardID == "mutated" {
		t.Fatal("snapshot/command alias")
	}
}

func TestPlayerValidation(t *testing.T) {
	for _, mutate := range []func([]game.Player) []game.Player{
		func(p []game.Player) []game.Player { return p[:2] },
		func(p []game.Player) []game.Player { p[1].ID = p[0].ID; return p },
		func(p []game.Player) []game.Player { p[1].RoleID = p[0].RoleID; return p },
		func(p []game.Player) []game.Player { p[1].RoleID = "missing"; return p },
		func(p []game.Player) []game.Player { p[1].Human = true; return p },
	} {
		if _, err := game.New(fixture(t), mutate(players()), 1); err == nil {
			t.Fatal("invalid players accepted")
		}
	}
	p := players()
	p[0].Human = false
	if _, err := game.New(fixture(t), p, 1); err != nil {
		t.Fatal("all AI rejected", err)
	}
}

func TestFairFollowUpAcrossPlayerCounts(t *testing.T) {
	for n := 2; n <= 8; n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := fixture(t)
			s.Players = game.PlayerLimits{Min: n, Max: n}
			s.Roles = nil
			s.Cards = nil
			var ps []game.Player
			var deck []string
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("seat-%d", i)
				s.Roles = append(s.Roles, game.Role{ID: id, Name: id, Title: id, Prompts: []string{"姓名？"}})
				ps = append(ps, game.Player{ID: id, RoleID: id})
			}
			for i := 0; i < n*10; i++ {
				id := fmt.Sprintf("card-%d", i)
				s.Cards = append(s.Cards, game.Card{ID: id, Text: "你如何選擇？"})
				deck = append(deck, id)
			}
			s.Stages = []game.Stage{{ID: "story", Deck: deck, Draw: game.Ordered, Turns: len(deck)}}
			s.Ending.AfterTurns = len(deck)
			e, err := game.New(s, ps, 0)
			if err != nil {
				t.Fatal(err)
			}
			for e.View().Phase != game.Finished {
				state := e.Snapshot()
				if state.Phase == game.FollowUp {
					if state.Actor == state.Answerer {
						t.Fatal("self follow-up")
					}
					if slices.Max(state.FollowUpCounts)-slices.Min(state.FollowUpCounts) > 1 {
						t.Fatalf("opportunity counts diverged: %v", state.FollowUpCounts)
					}
				}
				step(t, e)
			}
			for _, count := range e.Snapshot().FollowUpCounts {
				if count != 10 {
					t.Fatalf("unfair final counts: %v", e.Snapshot().FollowUpCounts)
				}
			}
		})
	}
}

func TestEarlyAndImmediateEnding(t *testing.T) {
	s := fixture(t)
	s.Ending.AfterTurns = 1
	e := newEngine(t, s, 0)
	finish(t, e)
	if e.Snapshot().NextDraw != 1 || e.Snapshot().CompletedTurns != 1 {
		t.Fatal("drew past fixed ending")
	}
	s.Ending = game.Ending{Mode: game.EndingCard, AfterQuestionCards: 0, FinalQuestion: "最後的選擇？"}
	found := false
	for seed := int64(0); seed < 100; seed++ {
		e = newEngine(t, s, seed)
		if !e.Snapshot().Deck[0].Ending {
			continue
		}
		found = true
		setup(t, e)
		if e.View().Phase != game.Finale {
			t.Fatal("immediate ending should follow character setup")
		}
		finish(t, e)
		if e.Snapshot().CompletedTurns != 0 {
			t.Fatal("immediate ending counted a turn")
		}
		break
	}
	if !found {
		t.Fatal("no immediate ending exercised")
	}
}
