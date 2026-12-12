package player

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"katha/internal/game"
	"katha/internal/llm"
)

type privateViews struct {
	Core    string        `json:"core"`
	Players []llm.Opinion `json:"players"`
}
type outputCharacter struct {
	Name     string   `json:"name,omitempty"`
	Answers  []string `json:"answers"`
	Goal     string   `json:"goal,omitempty"`
	Boundary string   `json:"boundary,omitempty"`
}

// Keep private_views first, including in the sole complete example in prompts.
type modelOutput struct {
	PrivateViews   *privateViews        `json:"private_views"`
	Action         game.Action          `json:"action"`
	Text           string               `json:"text,omitempty"`
	Character      *outputCharacter     `json:"character,omitempty"`
	PublicEntities []game.EntityMention `json:"entity_mentions,omitempty"`
}
type outputError struct {
	code, message string
	repairable    bool
}

func (e *outputError) Error() string { return e.message + " [" + e.code + "]" }
func outputProblem(code, message string, repairable bool) error {
	return &outputError{code, message, repairable}
}

// Only normalize unambiguous transport formatting: an exact code fence or two
// complementary root objects. Never choose between competing actions/values.
func decodeOutput(content string) (modelOutput, error) {
	var out modelOutput
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```json\n") && strings.HasSuffix(text, "\n```") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "\n```"))
	} else if strings.HasPrefix(text, "```\n") && strings.HasSuffix(text, "\n```") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```\n"), "\n```"))
	}
	d := json.NewDecoder(strings.NewReader(text))
	var objects []map[string]json.RawMessage
	for {
		var raw json.RawMessage
		err := d.Decode(&raw)
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, outputProblem("json_syntax", "LLM 回應含無效 JSON 或 JSON 後的非 JSON 內容", len(objects) == 0 && strings.HasPrefix(text, "{"))
		}
		fields := json.NewDecoder(bytes.NewReader(raw))
		token, tokenErr := fields.Token()
		if tokenErr != nil || token != json.Delim('{') {
			return out, outputProblem("json_object", "LLM 必須回傳 JSON 物件", false)
		}
		obj := map[string]json.RawMessage{}
		for fields.More() {
			key, _ := fields.Token()
			name := key.(string)
			if _, exists := obj[name]; exists {
				return out, outputProblem("duplicate_field", "JSON 物件內有重複欄位，不能選擇其中一份", false)
			}
			var value json.RawMessage
			if fields.Decode(&value) != nil {
				return out, outputProblem("json_syntax", "JSON 欄位格式無效", true)
			}
			obj[name] = value
		}
		objects = append(objects, obj)
		if len(objects) > 2 {
			return out, outputProblem("multiple_objects", "LLM 回傳超過兩個 JSON 物件", false)
		}
	}
	if len(objects) == 0 {
		return out, outputProblem("empty_output", "LLM 操作為空", false)
	}
	merged := objects[0]
	if len(objects) == 2 {
		viewsOnly := func(m map[string]json.RawMessage) bool { _, ok := m["private_views"]; return ok && len(m) == 1 }
		if !viewsOnly(objects[0]) && !viewsOnly(objects[1]) {
			return out, outputProblem("multiple_objects", "多個 JSON 物件不能無歧義合併", false)
		}
		for k, v := range objects[1] {
			if _, exists := merged[k]; exists {
				return out, outputProblem("conflicting_objects", "多個 JSON 物件有重複或衝突欄位", false)
			}
			merged[k] = v
		}
	}
	canonical, _ := json.Marshal(merged)
	strict := json.NewDecoder(bytes.NewReader(canonical))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&out); err != nil {
		return out, outputProblem("output_fields", "LLM 操作 JSON 欄位或型別無效", true)
	}
	return out, nil
}

func validateAction(out modelOutput, v game.View, maxChars int) (game.Command, error) {
	c := game.Command{Revision: v.Revision, PlayerID: v.PlayerID, Action: out.Action, Text: out.Text, PublicEntities: out.PublicEntities}
	if !slices.Contains(v.Allowed, out.Action) {
		return c, outputProblem("illegal_action", "LLM 提交了目前不允許的操作", false)
	}
	chars := utf8.RuneCountInString(c.Text)
	if out.Character != nil {
		c.Character = game.Character{Name: out.Character.Name, Answers: out.Character.Answers, Goal: out.Character.Goal, Boundary: out.Character.Boundary}
		if v.Role.Name != "" {
			if out.Character.Name != "" && out.Character.Name != v.Role.Name {
				return c, outputProblem("character_name", "角色姓名由 scenario 固定，不得改名", false)
			}
			c.Character.Name = v.Role.Name
		} else {
			chars += utf8.RuneCountInString(c.Character.Name) // Legacy model-generated name.
		}
		chars += utf8.RuneCountInString(c.Character.Goal) + utf8.RuneCountInString(c.Character.Boundary)
		for _, a := range c.Character.Answers {
			chars += utf8.RuneCountInString(a)
		}
	}
	if chars > maxChars {
		return c, outputProblem("output_length", "LLM 回答超過 max_output_chars", false)
	}
	if c.Action == game.CreateCharacter {
		if strings.TrimSpace(c.Text) != "" || strings.TrimSpace(c.Character.Name) == "" || len(c.Character.Answers) != len(v.Role.Prompts) {
			return c, outputProblem("character_fields", "LLM 角色資料或引導答案數量無效", false)
		}
		for _, a := range c.Character.Answers {
			if strings.TrimSpace(a) == "" {
				return c, outputProblem("character_answer", "LLM 角色答案為空", false)
			}
		}
		c.Text = ""
	} else {
		if out.Character != nil {
			return c, outputProblem("character_rewrite", "LLM 不得在此階段改寫角色資料", false)
		}
		if c.Action == game.Pass {
			if c.Text != "" {
				return c, outputProblem("pass_text", "LLM 略過操作必須沒有正文", false)
			}
		} else if strings.TrimSpace(c.Text) == "" {
			if v.Phase == game.FollowUp && c.Action == game.Ask {
				return c, outputProblem("empty_text", "LLM 已選 ask，但未提供追問正文 text", true)
			}
			return c, outputProblem("empty_text", "LLM 故事回答為空", false)
		}
	}
	return c, nil
}
func validatePerspective(out modelOutput, v game.View, roster []string) (llm.Perspective, error) {
	if out.PrivateViews == nil {
		return llm.Perspective{}, outputProblem("missing_private_views", "LLM 未提供更新後的私有看法", true)
	}
	p := llm.Perspective{PlayerID: v.PlayerID, ThroughRevision: v.Revision, Core: out.PrivateViews.Core, Players: out.PrivateViews.Players}
	if err := p.Validate(roster); err != nil {
		return p, outputProblem("invalid_private_views", fmt.Sprintf("LLM 私有看法無效: %s", err), true)
	}
	return p, nil
}
func sameStory(a, b game.Command) bool {
	return a.Action == b.Action && a.Text == b.Text && a.Character.Name == b.Character.Name && slices.Equal(a.Character.Answers, b.Character.Answers) && (a.Character.Goal == "" || a.Character.Goal == b.Character.Goal) && (a.Character.Boundary == "" || a.Character.Boundary == b.Character.Boundary)
}

func validateOutputMemory(c game.Command, s game.State) error {
	if c.Action == game.CreateCharacter && (strings.TrimSpace(c.Character.Goal) == "" || strings.TrimSpace(c.Character.Boundary) == "") {
		return outputProblem("missing_private_stakes", "建角須提供 character.goal 與 character.boundary，各用一句具體描述", true)
	}
	if err := game.ValidateMemory(c, s); err != nil {
		return outputProblem("invalid_memory", err.Error(), true)
	}
	return nil
}
