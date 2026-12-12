package game

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// RoleEntity is authored public information associated with an assigned role.
type RoleEntity struct {
	Name     string `yaml:"name" json:"name"`
	Kind     string `yaml:"kind" json:"kind"`
	Relation string `yaml:"relation" json:"relation"`
}

// EntityMention cites a public utterance, never a setup answer or private view.
// PlayerID identifies the associated player, not the person making the claim.
type EntityMention struct {
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	PlayerID       string `json:"player_id"`
	Relation       string `json:"relation"`
	Evidence       string `json:"evidence"`
	SourceRevision uint64 `json:"source_revision"`
}

type PublicEntity struct {
	EntityMention
	Source          string `json:"source"`
	SpeakerID       string `json:"speaker_id,omitempty"`
	CommandID       string `json:"command_id,omitempty"`
	MultiplePlayers bool   `json:"multiple_players,omitempty"`
}

// MemoryValidationError gives debug logs a stable reason without changing filtering.
type MemoryValidationError struct{ Code, Message string }

func (e *MemoryValidationError) Error() string { return e.Message }
func memoryError(code, message string) error   { return &MemoryValidationError{code, message} }
func MemoryErrorCode(err error) string {
	if e, ok := err.(*MemoryValidationError); ok {
		return e.Code
	}
	return "invalid_memory"
}

func validEntity(name, kind, relation string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 80 &&
		(kind == "person" || kind == "object") && strings.TrimSpace(relation) != "" && utf8.RuneCountInString(relation) <= 120
}

func validateRoleEntities(r Role) error {
	if len(r.PublicEntities) > 16 {
		return fmt.Errorf("too many public entities")
	}
	seen := map[string]bool{}
	for _, e := range r.PublicEntities {
		key := e.Kind + "\x00" + e.Name
		if !validEntity(e.Name, e.Kind, e.Relation) || (!strings.Contains(r.PublicFacts, e.Name) || !strings.Contains(r.PublicFacts, e.Relation)) || seen[key] {
			return fmt.Errorf("entity requires kind person/object, unique name present in public_facts, and relation")
		}
		seen[key] = true
	}
	return nil
}

func validateMemory(c Command, s State) error {
	if (strings.TrimSpace(c.Character.Goal) == "") != (strings.TrimSpace(c.Character.Boundary) == "") || utf8.RuneCountInString(c.Character.Goal) > 300 || utf8.RuneCountInString(c.Character.Boundary) > 300 {
		return memoryError("private_stakes", "private goal/boundary must be paired and at most 300 characters each")
	}
	if len(c.PublicEntities) > 8 {
		return memoryError("mention_limit", "at most eight public entity mentions per operation")
	}
	if len(c.PublicEntities) > 0 && (c.Action == CreateCharacter || c.Action == Pass) {
		return memoryError("private_or_pass_source", "setup/pass cannot publish entity mentions")
	}
	for _, e := range c.PublicEntities {
		known := false
		for _, p := range s.Players {
			if p.ID == e.PlayerID {
				known = true
			}
		}
		if !known || !validEntity(e.Name, e.Kind, e.Relation) || strings.TrimSpace(e.Evidence) == "" || utf8.RuneCountInString(e.Evidence) > 400 {
			return memoryError("invalid_entity", "invalid public entity or associated player")
		}
		if !strings.Contains(e.Evidence, e.Name) {
			return memoryError("name_not_in_evidence", "entity name must appear in evidence")
		}
		if !strings.Contains(e.Evidence, e.Relation) {
			return memoryError("relation_not_in_evidence", "entity relation must appear in evidence")
		}
		text := c.Text
		action := c.Action
		speaker := c.PlayerID
		if e.SourceRevision > c.Revision {
			return memoryError("future_source", "entity source is in the future")
		}
		if e.SourceRevision < c.Revision {
			if e.SourceRevision >= uint64(len(s.Records)) {
				return memoryError("unknown_source", "unknown entity source")
			}
			r := s.Records[e.SourceRevision]
			if r.Action == Ask {
				return memoryError("question_source", "questions are not entity evidence")
			}
			if r.Action == CreateCharacter || r.Action == Pass || (r.Action == Conclude && s.SealedFinale && s.Phase != Finished) {
				return memoryError("non_public_source", "entity source must be a public utterance")
			}
			text = r.Text
			action = r.Action
			speaker = r.PlayerID
		}
		if action == Ask {
			return memoryError("question_source", "questions are not entity evidence")
		}
		if !strings.Contains(text, e.Evidence) {
			return memoryError("evidence_not_in_source", "entity evidence must quote its public source exactly")
		}
		// A first-person quotation belongs to its original speaker. Associating
		// it with someone else needs that player's public name/ID in the quote.
		if e.PlayerID != speaker {
			named := strings.Contains(e.Evidence, e.PlayerID)
			for i, p := range s.Players {
				if p.ID == e.PlayerID && i < len(s.Characters) && s.Characters[i].Name != "" {
					named = named || strings.Contains(e.Evidence, s.Characters[i].Name)
				}
			}
			if !named {
				return memoryError("unnamed_associated_player", "association with another player requires their public name or ID in evidence")
			}
		}
	}
	return nil
}

// ValidateMemory checks optional annotations before an adapter submits a command.
func ValidateMemory(c Command, s State) error { return validateMemory(c, s) }

// PublicKnowledge is rebuilt from durable, accepted annotations and authored
// public role data. It never reads character answers, goals or perspectives.
// Disagreement is retained, not resolved by whichever speaker spoke last.
func PublicKnowledge(scenario Scenario, s State) []PublicEntity {
	var result []PublicEntity
	seen := map[PublicEntity]bool{}
	add := func(e PublicEntity) {
		if !seen[e] {
			seen[e] = true
			result = append(result, e)
		}
	}
	for _, p := range s.Players {
		for _, r := range scenario.Roles {
			if p.RoleID != r.ID {
				continue
			}
			for _, e := range r.PublicEntities {
				add(PublicEntity{EntityMention: EntityMention{Name: e.Name, Kind: e.Kind, Relation: e.Relation, PlayerID: p.ID, Evidence: r.PublicFacts}, Source: "scenario"})
			}
		}
	}
	for _, r := range s.Records[:UnsealedRecordCount(s)] {
		if r.Action == CreateCharacter || r.Action == Pass {
			continue
		}
		for _, e := range r.PublicEntities {
			if e.SourceRevision >= uint64(len(s.Records)) {
				continue
			}
			source := s.Records[e.SourceRevision]
			if source.Action == CreateCharacter || source.Action == Ask || source.Action == Pass || (source.Action == Conclude && s.SealedFinale && s.Phase != Finished) {
				continue
			}
			add(PublicEntity{EntityMention: e, Source: "utterance", SpeakerID: source.PlayerID, CommandID: source.CommandID})
		}
	}
	for i := range result {
		for j := 0; j < i; j++ {
			if result[i].Kind == result[j].Kind && result[i].Name == result[j].Name && result[i].PlayerID != result[j].PlayerID {
				result[i].MultiplePlayers = true
				result[j].MultiplePlayers = true
			}
		}
	}
	return result
}
