package game

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
)

type Phase string

const (
	Setup    Phase = "setup"
	Answer   Phase = "answer"
	FollowUp Phase = "follow_up"
	Reply    Phase = "reply"
	Finale   Phase = "finale"
	Finished Phase = "finished"
)

type Action string

const (
	CreateCharacter Action = "create_character"
	AnswerQuestion  Action = "answer"
	Ask             Action = "ask"
	Supplement      Action = "supplement"
	Pass            Action = "pass"
	ReplyToQuestion Action = "reply"
	Conclude        Action = "conclude"
)

var ErrIllegalOperation = errors.New("illegal operation")

type Player struct {
	ID, RoleID string
	Human      bool
}

// Character answers correspond one-to-one to the assigned role's prompts.
type Character struct {
	Name    string
	Answers []string
}
type Command struct {
	ID        string
	Revision  uint64
	PlayerID  string
	Action    Action
	Text      string
	Character Character
}
type Draw struct {
	StageID, CardID string
	Ending          bool
}
type Record struct {
	CommandID, PlayerID, StageID, CardID string
	Action                               Action
	Text                                 string
	Character                            Character
}
type Event struct {
	Kind, PlayerID, StageID, CardID string
	Revision                        uint64
}
type State struct {
	Revision        uint64
	Phase           Phase
	Players         []Player
	Characters      []Character
	Deck            []Draw // Actual seeded order, including the ending marker.
	NextDraw        int
	StageID, CardID string
	Answerer, Actor int
	CompletedTurns  int
	FollowUpCounts  []int
	FollowUpCursor  int
	Records         []Record
}
type View struct {
	Revision uint64
	Phase    Phase
	PlayerID string
	Role     Role
	Prompt   string
	Allowed  []Action
}

// Engine owns its data. Snapshots and returned views can be changed by callers
// without changing the engine. It is intended for one serialized session owner.
type Engine struct {
	scenario Scenario
	state    State
}

func New(s Scenario, players []Player, seed int64) (*Engine, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if len(players) < s.Players.Min || len(players) > s.Players.Max {
		return nil, invalid("players", "count outside scenario limits")
	}
	ids, roles := map[string]bool{}, map[string]bool{}
	humans := 0
	for i, p := range players {
		path := fmt.Sprintf("players[%d]", i)
		if err := required(path+".id", p.ID); err != nil {
			return nil, err
		}
		if ids[p.ID] {
			return nil, invalid(path+".id", "duplicate player ID")
		}
		ids[p.ID] = true
		found := false
		for _, r := range s.Roles {
			if r.ID == p.RoleID {
				found = true
			}
		}
		if !found || roles[p.RoleID] {
			return nil, invalid(path+".role_id", "role must exist and be assigned only once")
		}
		roles[p.RoleID] = true
		if p.Human {
			humans++
		}
	}
	if humans > 1 {
		return nil, invalid("players", "at most one human player is supported")
	}
	s = cloneScenario(s)
	rng := rand.New(rand.NewSource(seed))
	var deck []Draw
	for _, st := range s.Stages {
		ids := slices.Clone(st.Deck)
		if st.Draw == Shuffled {
			rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		}
		for _, id := range ids[:st.Turns] {
			deck = append(deck, Draw{StageID: st.ID, CardID: id})
		}
	}
	if s.Ending.Mode == EndingCard {
		// Insert at any boundary after the protected prefix, including the tail.
		pos := s.Ending.AfterQuestionCards + rng.Intn(len(deck)-s.Ending.AfterQuestionCards+1)
		deck = slices.Insert(deck, pos, Draw{Ending: true})
	}
	return &Engine{scenario: s, state: State{Phase: Setup, Players: slices.Clone(players), Characters: make([]Character, len(players)), Deck: deck, FollowUpCounts: make([]int, len(players))}}, nil
}

func (e *Engine) Snapshot() State { return cloneState(e.state) }
func (e *Engine) View() View {
	s := e.state
	v := View{Revision: s.Revision, Phase: s.Phase}
	if s.Phase == Finished {
		return v
	}
	v.PlayerID = s.Players[s.Actor].ID
	for _, r := range e.scenario.Roles {
		if r.ID == s.Players[s.Actor].RoleID {
			v.Role = r
			v.Role.Prompts = slices.Clone(r.Prompts)
		}
	}
	switch s.Phase {
	case Setup:
		v.Allowed = []Action{CreateCharacter}
	case Answer:
		v.Allowed = []Action{AnswerQuestion}
		for _, c := range e.scenario.Cards {
			if c.ID == s.CardID {
				v.Prompt = c.Text
			}
		}
	case FollowUp:
		v.Allowed = []Action{Ask, Supplement, Pass}
	case Reply:
		v.Allowed = []Action{ReplyToQuestion}
		v.Prompt = s.Records[len(s.Records)-1].Text
	case Finale:
		v.Allowed = []Action{Conclude}
		v.Prompt = e.scenario.Ending.FinalQuestion
	}
	return v
}

// Apply commits a single valid operation. On any error, state is unchanged.
// Revision and unique command IDs prevent replaying an accepted operation.
func (e *Engine) Apply(c Command) ([]Event, error) {
	v := e.View()
	bad := func(reason string) ([]Event, error) { return nil, fmt.Errorf("%w: %s", ErrIllegalOperation, reason) }
	if strings.TrimSpace(c.ID) == "" {
		return bad("command ID is required")
	}
	if c.Revision != e.state.Revision {
		return bad("stale revision")
	}
	for _, r := range e.state.Records {
		if r.CommandID == c.ID {
			return bad("duplicate command ID")
		}
	}
	if c.PlayerID != v.PlayerID || !slices.Contains(v.Allowed, c.Action) {
		return bad("wrong actor or action for phase")
	}
	if c.Action == CreateCharacter {
		if strings.TrimSpace(c.Character.Name) == "" || len(c.Character.Answers) != len(v.Role.Prompts) {
			return bad("character requires a name and an answer per role prompt")
		}
		for _, a := range c.Character.Answers {
			if strings.TrimSpace(a) == "" {
				return bad("character answers must not be blank")
			}
		}
		if c.Text != "" {
			return bad("character operation must not contain text")
		}
	} else {
		if c.Character.Name != "" || len(c.Character.Answers) != 0 {
			return bad("character data is only valid during setup")
		}
		if c.Action == Pass {
			if c.Text != "" {
				return bad("pass must not contain text")
			}
		} else if strings.TrimSpace(c.Text) == "" {
			return bad("text must not be blank")
		}
	}
	s := cloneState(e.state)
	s.Revision++
	record := Record{CommandID: c.ID, PlayerID: c.PlayerID, StageID: s.StageID, CardID: s.CardID, Action: c.Action, Text: c.Text, Character: Character{Name: c.Character.Name, Answers: slices.Clone(c.Character.Answers)}}
	s.Records = append(s.Records, record)
	events := []Event{{Kind: "operation_accepted", PlayerID: c.PlayerID, StageID: s.StageID, CardID: s.CardID}}
	switch s.Phase {
	case Setup:
		s.Characters[s.Actor] = record.Character
		s.Actor++
		if s.Actor == len(s.Players) {
			s.Actor = 0
			e.draw(&s, &events)
		}
	case Answer:
		s.Actor = chooseFollowUp(s)
		s.FollowUpCounts[s.Actor]++
		s.FollowUpCursor = (s.Actor + 1) % len(s.Players)
		s.Phase = FollowUp
	case FollowUp:
		if c.Action == Ask {
			s.Phase = Reply
			s.Actor = s.Answerer
		} else {
			e.completeTurn(&s, &events)
		}
	case Reply:
		e.completeTurn(&s, &events)
	case Finale:
		s.Actor++
		if s.Actor == len(s.Players) {
			s.Phase = Finished
			s.Actor = -1
			events = append(events, Event{Kind: "game_finished"})
		}
	}
	for i := range events {
		events[i].Revision = s.Revision
	}
	e.state = s
	return events, nil
}

func chooseFollowUp(s State) int {
	best := -1
	for offset := 0; offset < len(s.Players); offset++ {
		i := (s.FollowUpCursor + offset) % len(s.Players)
		if i != s.Answerer && (best < 0 || s.FollowUpCounts[i] < s.FollowUpCounts[best]) {
			best = i
		}
	}
	return best
}
func (e *Engine) completeTurn(s *State, events *[]Event) {
	s.CompletedTurns++
	s.Answerer = (s.Answerer + 1) % len(s.Players)
	if e.scenario.Ending.Mode == FixedTurns && s.CompletedTurns == e.scenario.Ending.AfterTurns {
		e.finale(s, events)
		return
	}
	e.draw(s, events)
}
func (e *Engine) draw(s *State, events *[]Event) {
	// Scenario validation guarantees enough draws and a reachable ending.
	d := s.Deck[s.NextDraw]
	s.NextDraw++
	if d.Ending {
		e.finale(s, events)
		return
	}
	s.Phase = Answer
	s.Actor = s.Answerer
	s.StageID = d.StageID
	s.CardID = d.CardID
	*events = append(*events, Event{Kind: "card_drawn", PlayerID: s.Players[s.Actor].ID, StageID: d.StageID, CardID: d.CardID})
}
func (e *Engine) finale(s *State, events *[]Event) {
	s.Phase = Finale
	s.Actor = 0
	s.CardID = ""
	*events = append(*events, Event{Kind: "ending_started", StageID: s.StageID})
}

func cloneScenario(s Scenario) Scenario {
	s.Roles = slices.Clone(s.Roles)
	for i := range s.Roles {
		s.Roles[i].Prompts = slices.Clone(s.Roles[i].Prompts)
	}
	s.Cards = slices.Clone(s.Cards)
	for i := range s.Cards {
		s.Cards[i].Tags = slices.Clone(s.Cards[i].Tags)
	}
	s.Stages = slices.Clone(s.Stages)
	for i := range s.Stages {
		s.Stages[i].Deck = slices.Clone(s.Stages[i].Deck)
	}
	return s
}
func cloneState(s State) State {
	s.Players = slices.Clone(s.Players)
	s.Deck = slices.Clone(s.Deck)
	s.FollowUpCounts = slices.Clone(s.FollowUpCounts)
	s.Characters = slices.Clone(s.Characters)
	for i := range s.Characters {
		s.Characters[i].Answers = slices.Clone(s.Characters[i].Answers)
	}
	s.Records = slices.Clone(s.Records)
	for i := range s.Records {
		s.Records[i].Character.Answers = slices.Clone(s.Records[i].Character.Answers)
	}
	return s
}
