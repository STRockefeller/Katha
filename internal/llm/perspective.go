package llm

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type Opinion struct {
	PlayerID string `json:"player_id"`
	Opinion  string `json:"opinion"`
}

// Perspective is private to PlayerID, refreshed from the information available
// before that player's operation. It is never shared in another player's input.
type Perspective struct {
	PlayerID        string    `json:"player_id"`
	ThroughRevision uint64    `json:"through_revision"`
	Core            string    `json:"core"`
	Players         []Opinion `json:"players"`
}

func (p Perspective) Clone() Perspective { p.Players = slices.Clone(p.Players); return p }
func (p Perspective) Validate(roster []string) error {
	if !slices.Contains(roster, p.PlayerID) || strings.TrimSpace(p.Core) == "" {
		return fmt.Errorf("private perspective owner/core is invalid")
	}
	if len(p.Players) != len(roster)-1 {
		return fmt.Errorf("private perspective must cover every other player")
	}
	seen := map[string]bool{}
	chars := utf8.RuneCountInString(p.Core)
	for _, other := range p.Players {
		if other.PlayerID == p.PlayerID || !slices.Contains(roster, other.PlayerID) || seen[other.PlayerID] || strings.TrimSpace(other.Opinion) == "" {
			return fmt.Errorf("invalid private opinion about another player")
		}
		seen[other.PlayerID] = true
		chars += utf8.RuneCountInString(other.Opinion)
	}
	if chars > 2000 {
		return fmt.Errorf("private perspectives exceed 2000 characters")
	}
	return nil
}
