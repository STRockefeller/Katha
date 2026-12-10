package game_test

import (
	"reflect"
	"testing"

	"katha/internal/game"
)

func TestPersonasIndependentOfControllersAndPlayerCount(t *testing.T) {
	pool := []game.Persona{{ID: "quiet", Title: "安靜", Description: "先聽再說"}, {ID: "direct", Title: "直接", Description: "直接表達觀點"}}
	players := make([]game.Player, 7)
	for i := range players {
		players[i].ID = "seat"
	}
	a, err := game.AssignPersonas(players, pool, 42)
	if err != nil {
		t.Fatal(err)
	}
	players[0].Human = true
	b, err := game.AssignPersonas(players, pool, 42)
	if err != nil {
		t.Fatal(err)
	}
	for i := range a {
		if a[i].Persona.ID == "" || a[i].Persona != b[i].Persona {
			t.Fatal("persona depended on controller or pool size limited players")
		}
	}
	again, err := game.AssignPersonas(players, pool, 42)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, b) {
		t.Fatal("assignment is not seeded")
	}
	if players[0].Persona.ID != "" {
		t.Fatal("input mutated")
	}
	if _, err = game.AssignPersonas(players, nil, 1); err == nil {
		t.Fatal("empty pool accepted")
	}
}
