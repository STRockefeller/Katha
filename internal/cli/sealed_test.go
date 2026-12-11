package cli

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"katha/internal/game"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
)

type sealedStore struct{ fail bool }

func (s *sealedStore) Save(session.Checkpoint) error {
	if s.fail {
		return fmt.Errorf("disk unavailable")
	}
	return nil
}

func TestSealedEndingsStayHiddenAcrossResumeAndSaveRetry(t *testing.T) {
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	p := 0.0
	spec.Play = &game.PlayOptions{FollowUpProbability: &p}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	configs := []session.PlayerConfig{{PlayerID: "a", Backend: session.Fake}, {PlayerID: "b", Backend: session.Fake}, {PlayerID: "c", Backend: session.Fake}}
	store := &sealedStore{}
	s, err := session.New(spec, ps, configs, 27, store)
	if err != nil {
		t.Fatal(err)
	}
	for s.View().Phase != game.Finale {
		c, _ := (player.Fake{}).Act(context.Background(), s.View())
		c.ID = s.CommandID()
		if err = s.Submit(c); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	for i := 0; i < 3; i++ {
		c, _ := (player.Fake{}).Act(context.Background(), s.View())
		c.ID = s.CommandID()
		c.Text = "SEALED_ENDING_" + c.PlayerID
		if i == 2 {
			store.fail = true
			if err = s.Submit(c); err == nil || !s.HasPending() {
				t.Fatal("expected pending save")
			}
			if bytes.Contains([]byte(session.Story(s.Checkpoint())), []byte("SEALED_ENDING")) {
				t.Fatal("pending ending leaked")
			}
			store.fail = false
			if err = s.RetrySave(); err != nil {
				t.Fatal(err)
			}
		} else if err = s.Submit(c); err != nil {
			t.Fatal(err)
		}
		showAccepted(s, &out)
		if i < 2 {
			if bytes.Contains(out.Bytes(), []byte("SEALED_ENDING")) || bytes.Contains([]byte(session.Story(s.Checkpoint())), []byte("SEALED_ENDING")) {
				t.Fatal("ending disclosed before all submissions")
			}
			s, err = session.Restore(s.Checkpoint(), store)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, p := range ps {
		if bytes.Count(out.Bytes(), []byte("SEALED_ENDING_"+p.ID)) != 1 {
			t.Fatal("ending not revealed exactly once")
		}
	}
}
