// Package player defines the adapter boundary used by the session UI.
package player

import (
	"context"
	"fmt"
	"slices"

	"katha/internal/game"
)

type Player interface {
	Act(context.Context, game.View) (game.Command, error)
}

// Fake is deterministic and intentionally labelled: it tests the flow, not
// story quality. DeepSeek will be a separate adapter in milestone 3.
type Fake struct{}

func (Fake) Act(ctx context.Context, v game.View) (game.Command, error) {
	if err := ctx.Err(); err != nil {
		return game.Command{}, err
	}
	c := game.Command{Revision: v.Revision, PlayerID: v.PlayerID}
	switch v.Phase {
	case game.Setup:
		c.Action = game.CreateCharacter
		c.Character.Name = v.Role.Name
		if c.Character.Name == "" {
			c.Character.Name = "測試角色 " + v.PlayerID
		} // Legacy unfinished save.
		c.Character.Goal = "帶著自己的行李平安回去"
		c.Character.Boundary = "不把同伴獨自留在危險中"
		for _, prompt := range v.Role.Prompts {
			c.Character.Answers = append(c.Character.Answers, "[假玩家] "+prompt+"：這段公開背景將在旅途中揭露。")
		}
	case game.Answer:
		c.Action = game.AnswerQuestion
		c.Text = fmt.Sprintf("[假玩家 %s] 我選擇相信同行者，並記住這次承諾。", v.PlayerID)
	case game.FollowUp:
		if slices.Contains(v.Allowed, game.Supplement) {
			c.Action = []game.Action{game.Ask, game.Supplement, game.Pass}[v.Revision%3]
		} else {
			c.Action = game.Ask
		}
		if c.Action == game.Ask {
			c.Text = "[假玩家] 這個選擇會讓你付出什麼？"
		}
		if c.Action == game.Supplement {
			c.Text = "[假玩家] 我目睹了這項承諾，也願意承擔後果。"
		}
	case game.Reply:
		c.Action = game.ReplyToQuestion
		c.Text = "[假玩家] 我願意付出返航的機會。"
	case game.Finale:
		c.Action = game.Conclude
		c.Text = "[假玩家] 我選擇離開，替留下的人保存故事。"
	default:
		return c, fmt.Errorf("no operation in phase %s", v.Phase)
	}
	return c, nil
}
