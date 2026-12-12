package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"katha/internal/game"
	"katha/internal/llm"
)

type Model struct {
	Client              llm.Client
	Config              llm.Config
	Instructions        string
	Scenario            game.Scenario
	State               game.State
	Observe             func(llm.Usage)
	OwnPerspective      llm.Perspective
	UpdatePerspective   func(llm.Perspective)
	DisableFormatRepair bool
	OnFormatRepair      func(string)
	OnMemoryWarning     func(string)
	Trace               func(TraceEvent)
}
type publicPlayer struct {
	Facts string `json:"public_facts,omitempty"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}
type publicRecord struct {
	Attribution string      `json:"attribution,omitempty"`
	Revision    uint64      `json:"revision"`
	SpeakerName string      `json:"speaker_name"`
	PlayerID    string      `json:"player_id"`
	Action      game.Action `json:"action"`
	Question    string      `json:"question,omitempty"`
	Text        string      `json:"text,omitempty"`
}
type followUpTarget struct {
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

func (m Model) Act(ctx context.Context, v game.View) (accepted game.Command, actErr error) {
	invocation := uint64(0)
	if m.Trace != nil {
		invocation = traceSequence.Add(1)
	}
	attempt := 0
	emit := func(e TraceEvent) {
		if m.Trace == nil {
			return
		}
		e.Invocation = invocation
		e.Revision = v.Revision
		e.PlayerID = v.PlayerID
		e.Phase = v.Phase
		if e.Attempt == 0 {
			e.Attempt = attempt
		}
		m.Trace(e)
	}
	validation := func(c game.Command, problem error) {
		e := TraceEvent{Kind: "validation", Command: commandForTrace(c)}
		traceProblem(&e, problem)
		emit(e)
	}
	defer func() {
		e := TraceEvent{Kind: "operation_result"}
		traceProblem(&e, actErr)
		if actErr == nil {
			e.Command = commandForTrace(accepted)
		}
		emit(e)
	}()
	var empty game.Command
	options := game.Options(m.Scenario, m.State)
	viewsEnabled := *options.PrivateViews
	v.Directive = game.Directive(m.State)
	publicLimit := game.UnsealedRecordCount(m.State)
	if err := m.Config.Validate(); err != nil {
		return empty, err
	}
	if m.Client == nil {
		return empty, fmt.Errorf("LLM client is required")
	}
	if v.Phase == game.Answer && m.State.CompletedTurns >= m.Config.MaxTurns {
		return empty, fmt.Errorf("已達一般回合安全上限；目前回合已暫停")
	}
	if m.State.Revision != v.Revision {
		return empty, fmt.Errorf("LLM context revision mismatch")
	}
	if m.State.Phase != v.Phase || m.State.Actor < 0 || m.State.Actor >= len(m.State.Players) || m.State.Players[m.State.Actor].ID != v.PlayerID {
		return empty, fmt.Errorf("LLM context actor/phase mismatch")
	}
	if m.OwnPerspective.PlayerID != "" && m.OwnPerspective.PlayerID != v.PlayerID {
		return empty, fmt.Errorf("private perspective belongs to another player")
	}
	var seated []publicPlayer
	var own game.Character
	var persona game.Persona
	var roster []string
	for i, p := range m.State.Players {
		roster = append(roster, p.ID)
		public := publicPlayer{ID: p.ID, Name: m.State.Characters[i].Name}
		for _, role := range m.Scenario.Roles {
			if role.ID == p.RoleID {
				public.Facts = role.PublicFacts
				if public.Name == "" {
					public.Name = role.Name
				}
				break
			}
		}
		seated = append(seated, public)
		if p.ID == v.PlayerID {
			own = m.State.Characters[i]
			persona = p.Persona
			// Derive private role data from the owner, never from a roster or
			// a potentially stale View supplied by an adapter.
			for _, role := range m.Scenario.Roles {
				if role.ID == p.RoleID {
					v.Role = role
					if own.Name == "" {
						own.Name = role.Name
					}
					break
				}
			}
		}
	}
	var records []publicRecord
	for revision, r := range m.State.Records[:publicLimit] {
		if r.Action == game.CreateCharacter {
			continue
		}
		item := publicRecord{Revision: uint64(revision), PlayerID: r.PlayerID, Action: r.Action, Text: r.Text}
		for _, p := range seated {
			if p.ID == r.PlayerID {
				item.SpeakerName = p.Name
			}
		}
		if r.Action == game.AnswerQuestion {
			for _, c := range m.Scenario.Cards {
				if c.ID == r.CardID {
					item.Question = c.Text
				}
			}
		}
		if r.Action == game.Conclude {
			item.Question = m.Scenario.Ending.FinalQuestion
		}
		if options.HistoryFormat == "attributed" {
			item.Attribution = fmt.Sprintf("%s（%s）公開說；text 中的第一人稱指這位發言者，不是 current_player。", item.SpeakerName, item.PlayerID)
		}
		records = append(records, item)
	}
	var target *followUpTarget
	if v.Phase == game.FollowUp || v.Phase == game.Reply {
		p := m.State.Players[m.State.Answerer]
		target = &followUpTarget{PlayerID: p.ID, Name: m.State.Characters[m.State.Answerer].Name}
		for i := len(records) - 1; i >= 0; i-- {
			if records[i].Action == game.AnswerQuestion {
				target.Answer = records[i].Text
				target.Question = records[i].Question
				break
			}
		}
	}
	var questioner *publicPlayer
	if v.Phase == game.Reply {
		for i := len(records) - 1; i >= 0; i-- {
			if records[i].Action == game.Ask {
				for _, p := range seated {
					if p.ID == records[i].PlayerID {
						copy := p
						questioner = &copy
					}
				}
				break
			}
		}
	}
	var contextPerspective *llm.Perspective
	if viewsEnabled {
		copy := m.OwnPerspective
		contextPerspective = &copy
	}
	anchor := struct {
		PlayerID string `json:"player_id"`
		Name     string `json:"name"`
		Goal     string `json:"private_goal"`
		Boundary string `json:"private_boundary"`
	}{v.PlayerID, own.Name, own.Goal, own.Boundary}
	input, err := json.Marshal(struct {
		Revision       uint64              `json:"revision"`
		Title          string              `json:"title"`
		Premise        string              `json:"premise"`
		Players        []publicPlayer      `json:"players"`
		Records        []publicRecord      `json:"accepted_story"`
		PlayerID       string              `json:"current_player"`
		Phase          game.Phase          `json:"phase"`
		Prompt         string              `json:"prompt"`
		Allowed        []game.Action       `json:"allowed_actions"`
		CoreSubject    string              `json:"core_subject"`
		OwnPerspective *llm.Perspective    `json:"own_perspective,omitempty"`
		FollowUpTarget *followUpTarget     `json:"follow_up_target,omitempty"`
		PublicEntities []game.PublicEntity `json:"public_entity_ledger"`
		Questioner     *publicPlayer       `json:"questioner,omitempty"`
		Role           game.Role           `json:"current_role"`
		OwnCharacter   game.Character      `json:"own_character"`
		OwnPersona     game.Persona        `json:"own_persona"`
		IdentityAnchor any                 `json:"identity_anchor"`
		TurnGuidance   string              `json:"turn_guidance"`
	}{v.Revision, m.Scenario.Title, m.Scenario.Premise, seated, records, v.PlayerID, v.Phase, v.Prompt, v.Allowed, m.Scenario.Focus, contextPerspective, target, game.PublicKnowledge(m.Scenario, m.State), questioner, v.Role, own, persona, anchor, currentGuidance(v, options)})
	if err != nil {
		return empty, err
	}
	system := responsePrompt(v, roster, m.Config.MaxOutputChars, m.Instructions, options)
	messages := []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: string(input)}}
	if messageBytes(messages) > m.Config.MaxInputBytes {
		return empty, fmt.Errorf("完整故事超過 max_input_bytes；已暫停，未截斷或摘要故事")
	}
	var usage llm.Usage
	defer func() {
		if m.Observe != nil {
			m.Observe(usage)
		}
	}()
	generate := func(config llm.Config, msgs []llm.Message) (llm.Result, error) {
		attempt++
		purpose := "initial"
		if attempt > 1 {
			purpose = "format_repair"
		}
		request := llm.Request{Config: config, Messages: append([]llm.Message(nil), msgs...)}
		requestCopy := request
		requestCopy.Messages = append([]llm.Message(nil), request.Messages...)
		emit(TraceEvent{Kind: "request", Purpose: purpose, Request: &requestCopy})
		callContext := ctx
		if m.Trace != nil {
			callContext = llm.WithHTTPTrace(ctx, func(h llm.HTTPTrace) { emit(TraceEvent{Kind: "http", Purpose: purpose, HTTP: &h}) })
		}
		result, err := m.Client.Generate(callContext, request)
		responseCopy := result
		e := TraceEvent{Kind: "response", Purpose: purpose, Response: &responseCopy}
		traceProblem(&e, err)
		emit(e)
		usage.PromptTokens += result.Usage.PromptTokens
		usage.CompletionTokens += result.Usage.CompletionTokens
		usage.TotalTokens += result.Usage.TotalTokens
		usage.DurationMS += result.Usage.DurationMS
		return result, err
	}
	result, err := generate(m.Config, messages)
	if err != nil {
		return empty, err
	}
	out, problem := decodeOutput(result.Content)
	command, actionErr := validateAction(out, v, m.Config.MaxOutputChars)
	if actionErr == nil {
		command = m.filterEntityMentions(command, emit)
	}
	var actionProblem *outputError
	missingAskText := errors.As(actionErr, &actionProblem) && actionProblem.code == "empty_text" && actionProblem.repairable
	var locked *game.Command
	if actionErr == nil {
		copy := command
		locked = &copy
	}
	if problem == nil {
		problem = actionErr
	}
	var perspective llm.Perspective
	if problem == nil {
		problem = validateOutputMemory(command, m.State)
	}
	if problem == nil {
		if viewsEnabled {
			perspective, problem = validatePerspective(out, v, roster)
		}
	}
	validation(command, problem)
	if problem != nil {
		var outputErr *outputError
		if m.DisableFormatRepair || !errors.As(problem, &outputErr) || !outputErr.repairable {
			return empty, problem
		}
		// A recognized but illegal action is never corrected into a legal one.
		if out.Action != "" && actionErr != nil && !missingAskText {
			return empty, actionErr
		}
		repairText := fmt.Sprintf("上一個輸出未接受：%s。依 system 的 output_contract 與階段格式範例修正一次，保留合法 action、text 與既有初始答案；只修正格式、依既有答案補齊 goal／boundary 或修正歸屬註記。不得改寫故事。", problem)
		if missingAskText {
			repairText = "你已選擇 action=ask，卻漏了 text。保留 action=ask，根據 follow_up_target 的公開回答與本回合追問方向，在 text 補上一句完整追問；不要重新回答原題、不要新增事件或虛構對方秘密，不要把問句放進 private_views 或 entity_mentions。保留已合法的其他欄位，只回傳一個完整 JSON 物件。"
		}
		if viewsEnabled {
			repairText += " 本局 private_views 必填並涵蓋其他玩家 ID。"
		} else {
			repairText += " 本局不需 private_views。"
		}
		repairText = strings.TrimSpace(repairText)
		repairMessages := append(append([]llm.Message(nil), messages...), llm.Message{Role: "assistant", Content: result.Content}, llm.Message{Role: "user", Content: repairText})
		if messageBytes(repairMessages) > m.Config.MaxInputBytes {
			return empty, fmt.Errorf("%w；格式補正會超出 max_input_bytes，未額外呼叫 API", problem)
		}
		if m.OnFormatRepair != nil {
			m.OnFormatRepair(outputErr.code)
		}
		config := m.Config
		config.Temperature = 0
		usage.FormatRepairs++
		repaired, err := generate(config, repairMessages)
		if err != nil {
			return empty, err
		}
		out, err = decodeOutput(repaired.Content)
		if err != nil {
			validation(game.Command{}, err)
			return empty, fmt.Errorf("一次格式補正後仍無效: %w", err)
		}
		command, err = validateAction(out, v, m.Config.MaxOutputChars)
		if err != nil {
			validation(command, err)
			return empty, err
		}
		command = m.filterEntityMentions(command, emit)
		if missingAskText && command.Action != game.Ask {
			problem := outputProblem("repair_changed_action", "補齊追問不得改變原有 ask 操作", false)
			validation(command, problem)
			return empty, problem
		}
		if locked != nil && !sameStory(*locked, command) {
			problem := outputProblem("repair_changed_story", "格式補正改寫了原有故事，未接受此操作", false)
			validation(command, problem)
			return empty, problem
		}
		if err = validateOutputMemory(command, m.State); err != nil {
			validation(command, err)
			return empty, fmt.Errorf("一次格式補正後仍無效: %w", err)
		}
		if viewsEnabled {
			perspective, err = validatePerspective(out, v, roster)
		}
		validation(command, err)
		if err != nil {
			return empty, fmt.Errorf("一次格式補正後仍無效: %w", err)
		}
	}
	if viewsEnabled && m.UpdatePerspective != nil {
		m.UpdatePerspective(perspective)
	}
	return command, nil
}
func messageBytes(messages []llm.Message) int {
	size := 0
	for _, msg := range messages {
		size += len(msg.Content)
	}
	return size
}

// An optional citation must never corrupt public memory or block otherwise
// valid speech. Core Apply remains strict; only valid annotations reach it.
func (m Model) filterEntityMentions(c game.Command, emit func(TraceEvent)) game.Command {
	if len(c.PublicEntities) == 0 {
		return c
	}
	original := c.PublicEntities
	c.PublicEntities = nil
	// A malformed private character is handled by normal validation/repair.
	if game.ValidateMemory(c, m.State) != nil {
		c.PublicEntities = original
		return c
	}
	for _, entry := range original {
		candidate := c
		candidate.PublicEntities = []game.EntityMention{entry}
		err := game.ValidateMemory(candidate, m.State)
		if err == nil && len(c.PublicEntities) >= 8 {
			err = &game.MemoryValidationError{Code: "mention_limit", Message: "at most eight public entity mentions per operation"}
		}
		if err == nil {
			c.PublicEntities = append(c.PublicEntities, entry)
		} else {
			emit(TraceEvent{Kind: "memory_rejection", Status: "ignored", Code: game.MemoryErrorCode(err), Error: err.Error(), Command: commandForTrace(candidate)})
		}
	}
	if dropped := len(original) - len(c.PublicEntities); dropped > 0 && m.OnMemoryWarning != nil {
		m.OnMemoryWarning(fmt.Sprintf("已忽略 %d 筆無有效公開來源或格式不合法的歸屬註記，不改寫正文。", dropped))
	}
	return c
}
