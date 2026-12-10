package game

import (
	"fmt"
	"math/rand"
	"slices"
)

// Persona describes a character style independently of controllers/providers.
type Persona struct {
	ID          string `yaml:"id" json:",omitempty"`
	Title       string `yaml:"title" json:",omitempty"`
	Description string `yaml:"description" json:",omitempty"`
}

func ValidatePersonas(pool []Persona) error {
	if len(pool) == 0 {
		return invalid("personas", "at least one personality is required")
	}
	seen := map[string]bool{}
	for i, p := range pool {
		prefix := fmt.Sprintf("personas[%d]", i)
		for _, field := range []struct{ name, value string }{{"id", p.ID}, {"title", p.Title}, {"description", p.Description}} {
			if err := required(prefix+"."+field.name, field.value); err != nil {
				return err
			}
		}
		if seen[p.ID] {
			return invalid(prefix+".id", "duplicate personality ID")
		}
		seen[p.ID] = true
	}
	return nil
}

// AssignPersonas shuffles each pool cycle. Reuse is allowed so a personality
// pool's size does not determine or limit the number of players.
func AssignPersonas(players []Player, pool []Persona, seed int64) ([]Player, error) {
	if err := ValidatePersonas(pool); err != nil {
		return nil, err
	}
	players = slices.Clone(players)
	pool = slices.Clone(pool)
	rng := rand.New(rand.NewSource(seed ^ 0x504552534f4e41))
	for i := range players {
		if i%len(pool) == 0 {
			rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		}
		players[i].Persona = pool[i%len(pool)]
	}
	return players, nil
}
