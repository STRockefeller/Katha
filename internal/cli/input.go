package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"katha/internal/game"
	"katha/internal/player"
)

var errQuit = errors.New("quit requested")

type line struct {
	text string
	err  error
}
type terminal struct {
	lines        <-chan line
	out          io.Writer
	pauses       bool
	formatRepair bool
	trace        func(player.TraceEvent)
	debugPath    string
	record       func(string, any)
}

func (t *terminal) pause(ctx context.Context) error {
	if !t.pauses {
		return nil
	}
	for {
		line, err := t.read(ctx, "按 Enter 繼續（/quit 離開） > ")
		if err != nil {
			return err
		}
		if line == "" {
			return nil
		}
		fmt.Fprintln(t.out, "請按 Enter，或輸入 /quit 離開。")
	}
}

// One input pump per run lets Ctrl+C cancel a blocked prompt. The process owns
// stdin; this function never closes a reader supplied by its caller.
func newTerminal(ctx context.Context, in io.Reader, out io.Writer) *terminal {
	ch := make(chan line)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(in)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		for scanner.Scan() {
			select {
			case ch <- line{text: scanner.Text()}:
			case <-ctx.Done():
				return
			}
		}
		err := scanner.Err()
		if err == nil {
			err = io.EOF
		}
		select {
		case ch <- line{err: err}:
		case <-ctx.Done():
		}
	}()
	return &terminal{lines: ch, out: out, formatRepair: true}
}
func (t *terminal) read(ctx context.Context, prompt string) (string, error) {
	fmt.Fprint(t.out, prompt)
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case l, ok := <-t.lines:
		if !ok {
			return "", io.EOF
		}
		if l.err != nil {
			return "", l.err
		}
		text := strings.TrimSpace(strings.TrimPrefix(l.text, "\ufeff"))
		if text == "/quit" {
			return "", errQuit
		}
		return text, nil
	}
}
func (t *terminal) text(ctx context.Context, prompt string) (string, error) {
	for {
		v, err := t.read(ctx, prompt)
		if err != nil {
			return "", err
		}
		if v != "" {
			return v, nil
		}
		fmt.Fprintln(t.out, "請輸入非空內容；/quit 可離開。")
	}
}
func (t *terminal) Act(ctx context.Context, v game.View) (game.Command, error) {
	c := game.Command{PlayerID: v.PlayerID, Revision: v.Revision}
	var err error
	switch v.Phase {
	case game.Setup:
		c.Action = game.CreateCharacter
		c.Character.Name = v.Role.Name
		if c.Character.Name == "" { // Only unfinished legacy saves still ask for a name.
			c.Character.Name, err = t.text(ctx, "角色姓名 > ")
			if err != nil {
				return c, err
			}
		} else {
			fmt.Fprintln(t.out, "角色姓名："+c.Character.Name)
		}
		for _, p := range v.Role.Prompts {
			a, err := t.text(ctx, p+" > ")
			if err != nil {
				return c, err
			}
			c.Character.Answers = append(c.Character.Answers, a)
		}
		c.Character.Goal, err = t.text(ctx, "私有目標（具體想保住誰或什麼） > ")
		if err != nil {
			return c, err
		}
		c.Character.Boundary, err = t.text(ctx, "私有底線（不願付出的代價） > ")
		if err != nil {
			return c, err
		}
	case game.FollowUp:
		menu := "追問 [a]／略過 [p] > "
		if slices.Contains(v.Allowed, game.Supplement) {
			menu = "追問 [a]／補充 [s]／略過 [p] > "
		}
		for {
			choice, err := t.read(ctx, menu)
			if err != nil {
				return c, err
			}
			switch strings.ToLower(choice) {
			case "a", "ask", "追問":
				c.Action = game.Ask
			case "s", "supplement", "補充":
				c.Action = game.Supplement
			case "p", "pass", "略過":
				c.Action = game.Pass
			default:
				fmt.Fprintln(t.out, "請選擇列出的操作。")
				continue
			}
			if !slices.Contains(v.Allowed, c.Action) {
				fmt.Fprintln(t.out, "請使用本回合列出的操作。")
				continue
			}
			break
		}
		if c.Action != game.Pass {
			c.Text, err = t.text(ctx, "內容 > ")
		}
	case game.Answer:
		c.Action = game.AnswerQuestion
		c.Text, err = t.text(ctx, "回答 > ")
	case game.Reply:
		c.Action = game.ReplyToQuestion
		c.Text, err = t.text(ctx, "回應追問 > ")
	case game.Finale:
		c.Action = game.Conclude
		c.Text, err = t.text(ctx, "結局回答 > ")
	default:
		err = fmt.Errorf("no input allowed in phase %s", v.Phase)
	}
	return c, err
}
