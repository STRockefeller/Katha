package session

import (
	"fmt"
	"strings"

	"katha/internal/game"
)

// Story is a readable export of public, accepted content only. It deliberately
// omits future cards, provider credentials, and internal scheduling fields.
func Story(cp Checkpoint) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n%s\n\n", cp.Scenario.Title, cp.Scenario.Premise)
	status := "進行中"
	if cp.State.Phase == game.Finished {
		status = "已完成"
	}
	fmt.Fprintf(&out, "狀態：%s；已完成回合：%d\n\n", status, cp.State.CompletedTurns)
	for _, r := range cp.State.Records[:game.UnsealedRecordCount(cp.State)] {
		if r.Action == game.CreateCharacter {
			fmt.Fprintf(&out, "## 角色：%s（%s）\n\n", r.Character.Name, r.PlayerID)
			for _, p := range cp.State.Players {
				if p.ID != r.PlayerID {
					continue
				}
				for _, role := range cp.Scenario.Roles {
					if role.ID == p.RoleID && role.PublicFacts != "" {
						fmt.Fprintf(&out, "%s\n\n", role.PublicFacts)
					}
				}
			}
			continue
		}
		label := map[game.Action]string{game.AnswerQuestion: "回答", game.Ask: "追問", game.Supplement: "補充", game.Pass: "略過", game.ReplyToQuestion: "回應追問", game.Conclude: "結局"}[r.Action]
		fmt.Fprintf(&out, "## %s：%s\n\n", label, r.PlayerID)
		if r.Action == game.AnswerQuestion {
			for _, c := range cp.Scenario.Cards {
				if c.ID == r.CardID {
					fmt.Fprintf(&out, "問題：%s\n\n", c.Text)
				}
			}
		}
		if r.Action == game.Conclude {
			fmt.Fprintf(&out, "最終問題：%s\n\n", cp.Scenario.Ending.FinalQuestion)
		}
		if r.Text != "" {
			fmt.Fprintf(&out, "%s\n\n", r.Text)
		}
	}
	if ledger := game.PublicKnowledge(cp.Scenario, cp.State); len(ledger) > 0 {
		fmt.Fprint(&out, "## 公開人物與物件記錄\n\n")
		for _, entry := range ledger {
			source := "劇本公開設定"
			if entry.Source == "utterance" {
				source = fmt.Sprintf("發言 #%d，%s", entry.SourceRevision+1, entry.SpeakerID)
			}
			note := ""
			if entry.MultiplePlayers {
				note = "；同名項目有多位玩家關聯，尚未裁定"
			}
			fmt.Fprintf(&out, "- %s｜%s｜關聯 %s｜%s｜%s%s\n  原文：%s\n", entry.Name, entry.Kind, entry.PlayerID, entry.Relation, source, note, entry.Evidence)
		}
	}
	return out.String()
}
