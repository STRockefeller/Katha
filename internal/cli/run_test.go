package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"katha/internal/cli"
	"katha/internal/game"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
	"katha/internal/storage"
)

type discardStore struct{}

func (discardStore) Save(session.Checkpoint) error { return nil }
func fixturePath(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func fake(t *testing.T, v game.View) game.Command {
	t.Helper()
	c, err := (player.Fake{}).Act(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func inputFor(c game.Command) string {
	if c.Action == game.CreateCharacter {
		return c.Character.Name + "\n" + strings.Join(c.Character.Answers, "\n") + "\n" + c.Character.Goal + "\n" + c.Character.Boundary + "\n"
	}
	if c.Action == game.Pass {
		return "p\n"
	}
	if c.Action == game.Ask {
		return "a\n" + c.Text + "\n"
	}
	if c.Action == game.Supplement {
		return "s\n" + c.Text + "\n"
	}
	return c.Text + "\n"
}

func TestCLIInterruptAndResumeAtHumanPhases(t *testing.T) {
	for _, target := range []game.Phase{game.Setup, game.Answer, game.FollowUp, game.Reply, game.Finale} {
		t.Run(string(target), func(t *testing.T) {
			dir := t.TempDir()
			save := filepath.Join(dir, "game.json")
			resource := filepath.Join(dir, "scenario.yaml")
			data, err := os.ReadFile(fixturePath(t))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(resource, data, 0600); err != nil {
				t.Fatal(err)
			}
			spec, err := scenario.LoadFile(resource)
			if err != nil {
				t.Fatal(err)
			}
			ps := []game.Player{{ID: "player-1", RoleID: "debtor", Human: true}, {ID: "player-2", RoleID: "navigator"}, {ID: "player-3", RoleID: "passenger"}}
			e, err := game.New(spec, ps, 1)
			if err != nil {
				t.Fatal(err)
			}
			var input strings.Builder
			for {
				v := e.View()
				if v.Phase == game.Finished {
					t.Fatalf("never reached %s for human", target)
				}
				if v.PlayerID == "player-1" && v.Phase == target {
					break
				}
				c := fake(t, v)
				if v.PlayerID == "player-1" {
					input.WriteString(inputFor(c))
				}
				c.ID = fmt.Sprint(v.Revision)
				if _, err = e.Apply(c); err != nil {
					t.Fatal(err)
				}
			}
			input.WriteString("/quit\n")
			var out bytes.Buffer
			if err = runFast(context.Background(), []string{"new", "-scenario", resource, "-save", save}, strings.NewReader(input.String()), &out); err != nil {
				t.Fatal(err, out.String())
			}
			file := storage.File{Path: save}
			cp, err := file.Load()
			if err != nil {
				t.Fatal(err)
			}
			if cp.State.Phase != target {
				t.Fatalf("want %s got %s", target, cp.State.Phase)
			}
			// Changing the original file cannot alter this game's resource snapshot.
			if err = os.WriteFile(resource, []byte("broken: ["), 0600); err != nil {
				t.Fatal(err)
			}
			expected, err := session.Restore(cp, discardStore{})
			if err != nil {
				t.Fatal(err)
			}
			input.Reset()
			for expected.View().Phase != game.Finished {
				v := expected.View()
				c := fake(t, v)
				if expected.Backend(v.PlayerID) == session.Manual {
					input.WriteString(inputFor(c))
				}
				c.ID = expected.CommandID()
				if err = expected.Submit(c); err != nil {
					t.Fatal(err)
				}
			}
			out.Reset()
			if err = runFast(context.Background(), []string{"resume", "-save", save}, strings.NewReader(input.String()), &out); err != nil {
				t.Fatal(err, out.String())
			}
			actual, err := file.Load()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.State, expected.Snapshot()) {
				t.Fatal("resume changed accepted answers, order, or continuation")
			}
			story, err := os.ReadFile(save + ".story.md")
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{"最後的航程", "角色：", "最終問題：", "狀態：已完成"} {
				if !strings.Contains(string(story), text) {
					t.Errorf("export missing %s", text)
				}
			}
		})
	}
}

func TestCLIAllFakeAndExport(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "game.json")
	var out bytes.Buffer
	args := []string{"new", "-scenario", fixturePath(t), "-save", save, "-human-seat", "0"}
	if err := runFast(context.Background(), args, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(save)
	if err != nil {
		t.Fatal(err)
	}
	if err = runFast(context.Background(), args, strings.NewReader(""), &out); err == nil {
		t.Fatal("new overwrote existing game")
	}
	after, _ := os.ReadFile(save)
	if !bytes.Equal(before, after) {
		t.Fatal("existing save changed")
	}
	if err = runFast(context.Background(), []string{"resume", "-save", save}, strings.NewReader(""), &out); err != nil {
		t.Fatal("completed resume not idempotent", err)
	}
	path := filepath.Join(dir, "export.md")
	if err = runFast(context.Background(), []string{"export", "-save", save, "-out", path}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	story, _ := os.ReadFile(path)
	if strings.Contains(string(story), "FollowUpCursor") || strings.Contains(string(story), "ScenarioSHA256") {
		t.Fatal("internal state leaked to export")
	}
}

func TestCLIInputAndArguments(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"help"}, {"new", "-h"}, {"resume", "-h"}, {"export", "-h"}} {
		if err := runFast(context.Background(), args, strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"unknown"}, {"new", "-players", "-1"}, {"new", "extra"}, {"new", "-unknown"}} {
		if err := runFast(context.Background(), args, strings.NewReader(""), &out); err == nil {
			t.Fatal("bad args accepted", args)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runFast(ctx, []string{"help"}, strings.NewReader(""), &out); err == nil {
		t.Fatal("cancellation ignored")
	}
	// EOF halfway through character entry does not accept a partial character.
	save := filepath.Join(t.TempDir(), "partial.json")
	if err := runFast(context.Background(), []string{"new", "-scenario", fixturePath(t), "-save", save}, strings.NewReader("\n姓名\n"), &out); err != nil {
		t.Fatal(err)
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Characters[0].Name != "" {
		t.Fatal("partial character saved as accepted")
	}
}

func runFast(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	args = append([]string(nil), args...)
	if len(args) > 0 && (args[0] == "new" || args[0] == "resume") {
		args = append(args, "-auto-advance")
	}
	if len(args) > 0 && args[0] == "new" {
		args = append(args, "-seed", "1")
	}
	return cli.Run(ctx, args, in, out)
}
