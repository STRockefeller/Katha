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
	Persona    Persona `json:",omitempty"`
}

// Character answers correspond one-to-one to the assigned role's prompts.
type Character struct {
	Goal     string `json:",omitempty"`
	Boundary string `json:",omitempty"`
	Name     string
	Answers  []string
}
type Command struct {
	PublicEntities []EntityMention `json:",omitempty"`
	ID             string
	Revision       uint64
	PlayerID       string
	Action         Action
	Text           string
	Character      Character
}
type Draw struct {
	StageID, CardID string
	Ending          bool
}
type Record struct {
	PublicEntities                       []EntityMention `json:",omitempty"`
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
	Narrative       *NarrativePlan `json:",omitempty"`
	SealedFinale    bool           `json:",omitempty"`
	RulesVersion    int
	TurnOrder       []int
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
	Directive *TurnDirective `json:",omitempty"`
	Revision  uint64
	Phase     Phase
	PlayerID  string
	Role      Role
	Prompt    string
	Allowed   []Action
}

// Engine owns its data. Snapshots and returned views can be changed by callers
// without changing the engine. It is intended for one serialized session owner.
type Engine struct {
	scenario Scenario
	state    State
}

func New(s Scenario, players []Player, seed int64) (*Engine, error) {
	return newEngine(s, players, seed, true)
}

func newEngine(s Scenario, players []Player, seed int64, requireNames bool) (*Engine, error) {
	if err := s.validate(requireNames); err != nil {
		return nil, err
	}
	if len(players) < s.Players.Min || len(players) > s.Players.Max {
		return nil, invalid("players", "count outside scenario limits")
	}
	players = slices.Clone(players)
	assigned := map[string]bool{}
	for _, p := range players {
		if p.RoleID != "" {
			assigned[p.RoleID] = true
		}
	}
	var available []string
	for _, role := range s.Roles {
		if !assigned[role.ID] {
			available = append(available, role.ID)
		}
	}
	roleRNG := rand.New(rand.NewSource(seed ^ 0x524f4c45))
	roleRNG.Shuffle(len(available), func(i, j int) { available[i], available[j] = available[j], available[i] })
	nextRole := 0
	for i := range players {
		if players[i].RoleID == "" {
			if nextRole >= len(available) {
				return nil, invalid("players", "not enough unassigned roles")
			}
			players[i].RoleID = available[nextRole]
			nextRole++
		}
	}
	ids, roles := map[string]bool{}, map[string]bool{}
	humans := 0
	for i, p := range players {
		path := fmt.Sprintf("players[%d]", i)
		if p.Persona != (Persona{}) {
			if err := ValidatePersonas([]Persona{p.Persona}); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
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
	order := make([]int, len(players))
	for i := range order {
		order[i] = i
	}
	orderRNG := rand.New(rand.NewSource(seed ^ 0x5455524e))
	orderRNG.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	return &Engine{scenario: s, state: State{Narrative: planNarrative(s, seed, len(players)), SealedFinale: true, RulesVersion: 1, TurnOrder: order, Answerer: order[0], Actor: order[0], Phase: Setup, Players: slices.Clone(players), Characters: make([]Character, len(players)), Deck: deck, FollowUpCounts: make([]int, len(players))}}, nil
}

func (e *Engine) Snapshot() State { return cloneState(e.state) }
func (e *Engine) View() View {
	s := e.state
	v := View{Revision: s.Revision, Phase: s.Phase, Directive: Directive(s)}
	if s.Phase == Finished {
		return v
	}
	v.PlayerID = s.Players[s.Actor].ID
	for _, r := range e.scenario.Roles {
		if r.ID == s.Players[s.Actor].RoleID {
			v.Role = r
			v.Role.Prompts = slices.Clone(r.Prompts)
			v.Role.PublicEntities = slices.Clone(r.PublicEntities)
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
		v.Allowed = []Action{Ask, Pass}
		if s.RulesVersion == 0 {
			v.Allowed = []Action{Ask, Supplement, Pass}
		}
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
	if err := validateMemory(c, e.state); err != nil {
		return bad(err.Error())
	}
	if c.Action == CreateCharacter {
		if v.Role.Name != "" && c.Character.Name != v.Role.Name {
			return bad("character name must match assigned scenario role")
		}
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
		if c.Character.Name != "" || len(c.Character.Answers) != 0 || c.Character.Goal != "" || c.Character.Boundary != "" {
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
	record := Record{CommandID: c.ID, PlayerID: c.PlayerID, StageID: s.StageID, CardID: s.CardID, Action: c.Action, Text: c.Text, Character: Character{Name: c.Character.Name, Answers: slices.Clone(c.Character.Answers), Goal: c.Character.Goal, Boundary: c.Character.Boundary}, PublicEntities: slices.Clone(c.PublicEntities)}
	s.Records = append(s.Records, record)
	events := []Event{{Kind: "operation_accepted", PlayerID: c.PlayerID, StageID: s.StageID, CardID: s.CardID}}
	switch s.Phase {
	case Setup:
		s.Characters[s.Actor] = record.Character
		s.Actor = nextSeat(s, s.Actor)
		if s.Actor == firstSeat(s) {
			e.draw(&s, &events)
		}
	case Answer:
		if d := Directive(s); d != nil && !d.FollowUp {
			e.completeTurn(&s, &events)
			break
		}
		s.Actor = nextSeat(s, s.Answerer)
		if s.RulesVersion == 0 {
			s.Actor = chooseFollowUp(s)
		}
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
		s.Actor = nextSeat(s, s.Actor)
		if s.Actor == firstSeat(s) {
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
func firstSeat(s State) int {
	if s.RulesVersion == 0 {
		return 0
	}
	return s.TurnOrder[0]
}
func nextSeat(s State, current int) int {
	if s.RulesVersion == 0 {
		return (current + 1) % len(s.Players)
	}
	pos := slices.Index(s.TurnOrder, current)
	return s.TurnOrder[(pos+1)%len(s.TurnOrder)]
}
func (e *Engine) completeTurn(s *State, events *[]Event) {
	s.CompletedTurns++
	s.Answerer = nextSeat(*s, s.Answerer)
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
	s.Actor = firstSeat(*s)
	s.CardID = ""
	*events = append(*events, Event{Kind: "ending_started", StageID: s.StageID})
}

func cloneScenario(s Scenario) Scenario {
	if s.Play != nil {
		p := *s.Play
		p.Connections = slices.Clone(p.Connections)
		p.Tones = slices.Clone(p.Tones)
		if p.PrivateViews != nil {
			x := *p.PrivateViews
			p.PrivateViews = &x
		}
		if p.FollowUpProbability != nil {
			x := *p.FollowUpProbability
			p.FollowUpProbability = &x
		}
		s.Play = &p
	}
	s.Roles = slices.Clone(s.Roles)
	for i := range s.Roles {
		s.Roles[i].Prompts = slices.Clone(s.Roles[i].Prompts)
		s.Roles[i].PublicEntities = slices.Clone(s.Roles[i].PublicEntities)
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
	if s.Narrative != nil {
		p := *s.Narrative
		p.Turns = slices.Clone(p.Turns)
		s.Narrative = &p
	}
	s.TurnOrder = slices.Clone(s.TurnOrder)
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
		s.Records[i].PublicEntities = slices.Clone(s.Records[i].PublicEntities)
	}
	return s
}
