// Package cli implements the local game interface; it contains no game rules.
package cli

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"katha/internal/config"
	"katha/internal/debuglog"
	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/llm/deepseek"
	"katha/internal/llm/localllm"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
	"katha/internal/storage"
)

func Run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	return run(ctx, args, in, out, func() (llm.Client, error) { return deepseek.New(os.Getenv("DEEPSEEK_API_KEY"), deepseek.Endpoint, nil) })
}
func run(ctx context.Context, args []string, in io.Reader, out io.Writer, makeClient func() (llm.Client, error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, "Katha\n  new     建立遊戲（真人＋DeepSeek 或假玩家）\n  resume  從 JSON 存檔繼續\n  export  匯出已接受的故事\n  validate 檢查劇本、LLM 設定與性格池，不呼叫 API\n使用 <指令> -h 查看選項。輸入 /quit 或按 Ctrl+C 可離開。")
		return nil
	}
	command := args[0]
	if command == "validate" {
		return validateResources(args[1:], out)
	}
	if command != "new" && command != "resume" && command != "export" {
		return fmt.Errorf("unknown command %q", command)
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	save := flags.String("save", "saves/game.json", "JSON 存檔路徑；new 不覆寫現有遊戲")
	autoAdvance := flags.Bool("auto-advance", false, "自動繼續段落，供批次或快速測試使用")
	formatRepair := flags.Bool("format-repair", true, "輸出格式錯誤時最多補正一次；可設 false 關閉額外呼叫")
	var debug bool
	var debugPath string
	if command != "export" {
		flags.BoolVar(&debug, "debug", false, "將私有診斷 JSONL 寫入 logs/（不呼叫額外 API）")
		flags.StringVar(&debugPath, "debug-log", "", "指定新的私有診斷 JSONL 檔案；存在時拒絕覆寫")
	}
	var resource *string
	var count, human *int
	var maxTurns *int
	var seed *int64
	var configPath, backend, model *string
	var baseURL *string
	var personaPath *string
	if command == "new" {
		resource = flags.String("scenario", "userdata/scenarios/my-story.yaml", "YAML 劇本路徑")
		count = flags.Int("players", 0, "玩家數，0 使用劇本下限")
		maxTurns = flags.Int("max-turns", llm.DefaultConfig().MaxTurns, "LLM 對局一般回合安全上限，須涵蓋劇本結局")
		human = flags.Int("human-seat", 1, "真人座位，從 1 起算；0 為全假玩家")
		seed = flags.Int64("seed", 0, "隨機種子；省略時每局隨機，指定值可重現")
		configPath = flags.String("config", "", "LLM 供應商與生成參數 YAML，不定義玩家")
		personaPath = flags.String("personas", "", "可選的性格池 YAML，與 LLM 來源無關")
		backend = flags.String("backend", session.Fake, "自動玩家：fake、deepseek 或 localllm")
		model = flags.String("model", "", "模型名稱／server alias，依來源使用預設")
		baseURL = flags.String("base-url", "", "localllm API 根網址，例如 http://127.0.0.1:8080/v1")
	}
	var output *string
	if command == "export" {
		output = flags.String("out", "", "故事輸出路徑，預設 <save>.story.md")
	} else {
		output = flags.String("export", "", "完成時匯出路徑，預設 <save>.story.md")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	var diagnostic *debuglog.Log
	if debug || debugPath != "" {
		if debugPath != "" && (sameDebugPath(debugPath, *save) || (*output != "" && sameDebugPath(debugPath, *output)) || (*output == "" && sameDebugPath(debugPath, *save+".story.md"))) {
			return fmt.Errorf("debug log 不可與存檔或故事匯出使用相同路徑")
		}
		if debugPath != "" {
			for _, input := range []*string{resource, configPath, personaPath} {
				if input != nil && *input != "" && sameDebugPath(debugPath, *input) {
					return fmt.Errorf("debug log 不可與輸入 YAML 使用相同路徑")
				}
			}
		}
		var openErr error
		diagnostic, openErr = debuglog.Open(debugPath)
		if openErr != nil {
			return fmt.Errorf("無法建立 debug log：%w", openErr)
		}
		defer diagnostic.Close()
		fmt.Fprintln(out, "Debug log：", diagnostic.Path())
	}
	file := storage.File{Path: *save}
	var s *session.Session
	var clients map[string]llm.Client
	var err error
	if command == "new" {
		explicitSeed := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "seed" {
				explicitSeed = true
			}
		})
		if !explicitSeed {
			var data [8]byte
			if _, err = rand.Read(data[:]); err != nil {
				return err
			}
			*seed = int64(binary.LittleEndian.Uint64(data[:]))
		}
		if _, err = os.Lstat(*save); err == nil {
			return fmt.Errorf("存檔已存在；請使用 resume 或指定另一個 -save 路徑")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		var spec game.Scenario
		spec, err = scenario.LoadFile(*resource)
		if err != nil {
			return err
		}
		var configs []session.PlayerConfig
		settings := llm.DefaultConfig()
		connection, apiKeyEnv := "", ""
		controller := *backend
		backendSet, modelSet := false, false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "backend" {
				backendSet = true
			}
			if f.Name == "model" {
				modelSet = true
			}
		})
		if *configPath != "" {
			profile, loadErr := config.LoadFile(*configPath)
			if loadErr != nil {
				return loadErr
			}
			settings = profile.Settings()
			connection, apiKeyEnv = profile.BaseURL, profile.APIKeyEnv
			if !backendSet {
				controller = profile.Provider
			}
		}
		if controller == session.LocalLLM && *configPath == "" {
			settings.Model = localllm.DefaultModel
		}
		if controller == session.LocalLLM && connection == "" {
			connection = localllm.DefaultBaseURL
		}
		if *baseURL != "" {
			if controller != session.LocalLLM {
				return fmt.Errorf("-base-url 僅適用 localllm")
			}
			connection = *baseURL
		}
		if controller == session.LocalLLM {
			if err := localllm.ValidateBaseURL(connection); err != nil {
				return err
			}
		}
		if modelSet {
			settings.Model = *model
		}
		settings.MaxTurns = *maxTurns
		if controller != session.Fake && !session.IsModel(controller) {
			return fmt.Errorf("backend must be fake, deepseek or localllm")
		}
		n := *count
		if n == 0 {
			n = spec.Players.Min
		}
		if n < spec.Players.Min || n > spec.Players.Max {
			return fmt.Errorf("players must be between %d and %d", spec.Players.Min, spec.Players.Max)
		}
		if *human < 0 || *human > n {
			return fmt.Errorf("human-seat must be between 0 and %d", n)
		}
		var seats []game.Player
		for i := 0; i < n; i++ {
			cfg := session.PlayerConfig{PlayerID: fmt.Sprintf("player-%d", i+1), Backend: controller}
			if *human == i+1 {
				cfg.Backend = session.Manual
			}
			if session.IsModel(cfg.Backend) {
				cfg.Generation = settings
				if cfg.Backend == session.LocalLLM {
					cfg.BaseURL = connection
					cfg.APIKeyEnv = apiKeyEnv
				}
			}
			seats = append(seats, game.Player{ID: cfg.PlayerID, RoleID: cfg.RoleID, Human: cfg.Backend == session.Manual})
			configs = append(configs, cfg)
		}
		if *personaPath != "" {
			pool, loadErr := config.LoadPersonasFile(*personaPath)
			if loadErr != nil {
				return loadErr
			}
			seats, err = game.AssignPersonas(seats, pool, *seed)
			if err != nil {
				return err
			}
		}
		if hasModels(configs) {
			clients, err = sessionClients(configs, makeClient)
			if err != nil {
				return err
			}
		}
		s, err = session.New(spec, seats, configs, *seed, file)
	} else {
		var cp session.Checkpoint
		cp, err = file.Load()
		if err == nil {
			s, err = session.Restore(cp, file)
		}
	}
	if err != nil {
		return err
	}
	storyPath := *output
	if storyPath == "" {
		storyPath = *save + ".story.md"
	}
	if command == "export" {
		if err = storage.Export(storyPath, session.Story(s.Checkpoint())); err != nil {
			return err
		}
		fmt.Fprintln(out, "故事已匯出：", storyPath)
		return nil
	}
	if clients == nil && s.View().Phase != game.Finished && hasModels(s.Checkpoint().Players) {
		clients, err = sessionClients(s.Checkpoint().Players, makeClient)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "%s\n%s\n\n存檔：%s\n輸入 /quit 可離開。\n", s.Scenario().Title, s.Scenario().Premise, *save)
	for _, cfg := range s.Checkpoint().Players {
		if session.IsModel(cfg.Backend) {
			fmt.Fprintf(out, "%s：%s / %s\n", cfg.PlayerID, cfg.Backend, cfg.Generation.Model)
		} else {
			fmt.Fprintf(out, "%s：%s\n", cfg.PlayerID, cfg.Backend)
		}
	}
	if command == "resume" {
		fmt.Fprintln(out, "\n已保存的故事：\n"+session.Story(s.Checkpoint()))
	}
	t := newTerminal(ctx, in, out)
	if diagnostic != nil {
		t.debugPath = diagnostic.Path()
		diagnostic.SetSecrets(debugSecrets(s.Checkpoint().Players))
		warned := false
		t.record = func(kind string, data any) {
			if writeErr := diagnostic.Record(kind, data); writeErr != nil && !warned {
				warned = true
				fmt.Fprintln(out, "Debug log 寫入失敗，後續記錄停用；遊戲照常進行：", writeErr)
			}
		}
		t.trace = func(event player.TraceEvent) { t.record("model", event) }
		cp := s.Checkpoint()
		t.record("session", struct {
			GameID          string           `json:"game_id"`
			Command         string           `json:"command"`
			Save            string           `json:"save"`
			Seed            int64            `json:"seed"`
			ScenarioID      string           `json:"scenario_id"`
			ScenarioVersion string           `json:"scenario_version"`
			Play            game.PlayOptions `json:"play"`
		}{cp.GameID, command, *save, cp.Seed, cp.Scenario.ID, cp.Scenario.Version, game.Options(cp.Scenario, cp.State)})
	}

	t.pauses = !*autoAdvance
	t.formatRepair = *formatRepair
	if command == "resume" {
		showOwnCharacter(s, out)
	}
	if err = t.pause(ctx); err != nil {
		if errors.Is(err, errQuit) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	if err = playWithClients(ctx, s, t, *save, func(id string) llm.Client { return clients[id] }); err != nil {
		return err
	}
	if s.View().Phase == game.Finished {
		if err = storage.Export(storyPath, session.Story(s.Checkpoint())); err != nil {
			return fmt.Errorf("遊戲已完成且已存檔，但故事匯出失敗；可另用 export 指令：%w", err)
		}
		fmt.Fprintln(out, "故事已完成並匯出：", storyPath)
	}
	return nil
}

func play(ctx context.Context, s *session.Session, t *terminal, path string) error {
	return playWithClient(ctx, s, t, path, nil)
}
func hasModels(configs []session.PlayerConfig) bool {
	for _, c := range configs {
		if session.IsModel(c.Backend) {
			return true
		}
	}
	return false
}
func playWithClient(ctx context.Context, s *session.Session, t *terminal, path string, client llm.Client) error {
	return playWithClients(ctx, s, t, path, func(string) llm.Client { return client })
}
func playWithClients(ctx context.Context, s *session.Session, t *terminal, path string, clientFor func(string) llm.Client) error {
	for s.View().Phase != game.Finished || s.HasPending() {
		if s.HasPending() {
			choice, err := t.read(ctx, "寫入尚未成功。輸入 retry 重試；/quit 離開（本次候選操作將遺失） > ")
			if err != nil {
				return fmt.Errorf("候選操作尚未保存；磁碟仍是上一筆成功存檔：%w", err)
			}
			if choice != "retry" {
				fmt.Fprintln(t.out, "請輸入 retry 或 /quit。")
				continue
			}
			if err = s.RetrySave(); err != nil {
				if t.record != nil {
					t.record("save_failed", map[string]any{"revision": s.Snapshot().Revision, "error": err.Error()})
				}
				fmt.Fprintln(t.out, "存檔失敗：", err)
				continue
			}
			if t.record != nil {
				t.record("committed", map[string]any{"revision": s.Snapshot().Revision, "after_save_retry": true})
			}
			showAccepted(s, t.out)
			if err = t.pause(ctx); err != nil {
				if errors.Is(err, errQuit) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
					return nil
				}
				return err
			}
			continue
		}
		if ctx.Err() != nil {
			fmt.Fprintln(t.out, "已停止；可從最後成功存檔繼續：", path)
			return nil
		}
		v := s.View()
		name := v.PlayerID
		state := s.Snapshot()
		for i, p := range state.Players {
			if p.ID == v.PlayerID && state.Characters[i].Name != "" {
				name = state.Characters[i].Name + "（" + v.PlayerID + "）"
			}
		}
		fmt.Fprintf(t.out, "\n[%s] %s\n", phaseLabel(v.Phase), name)
		if d := v.Directive; d != nil {
			if v.Phase == game.Answer {
				labels := map[string]string{"core": "核心關聯", "other_player": "其他玩家的公開資訊", "history": "前文的新後果", "direct": "直接回答"}
				fmt.Fprintln(t.out, "本回合敘事方向：", labels[d.Connection])
				if d.Tone != "" {
					fmt.Fprintln(t.out, "本段基調（不合適可降低強度）：", map[string]string{"light": "光明", "gray": "灰色", "shadow": "陰影"}[d.Tone])
				}
			}
			if v.Phase == game.FollowUp {
				fmt.Fprintln(t.out, "獲得追問機會，可略過；唯一方向：", map[string]string{"motivation": "質疑動機（不預設有罪）", "cost": "揭露代價", "contradiction": "檢視公開矛盾（沒有值得問的矛盾就略過）"}[d.QuestionDirection])
			}
		}
		if s.Backend(v.PlayerID) == session.Manual && v.Phase == game.Setup {
			fmt.Fprintf(t.out, "你的角色：%s\n%s\n", v.Role.Title, v.Role.Background+"\n"+v.Role.PublicFacts)
			if p := state.Players[state.Actor].Persona; p.ID != "" {
				fmt.Fprintf(t.out, "你的基礎性格：%s\n%s\n", p.Title, p.Description)
			}
		}
		if v.Prompt != "" {
			fmt.Fprintln(t.out, v.Prompt)
		}
		var adapter player.Player = player.Fake{}
		backend := s.Backend(v.PlayerID)
		var usage llm.Usage
		var perspective llm.Perspective
		if backend == session.Manual {
			adapter = t
		} else if session.IsModel(backend) {
			cfg := s.PlayerConfig(v.PlayerID)
			adapter = player.Model{Trace: t.trace, Client: clientFor(v.PlayerID), Config: cfg.Generation, Instructions: cfg.Instructions, Scenario: s.Scenario(), State: s.Snapshot(), OwnPerspective: s.Perspective(v.PlayerID), DisableFormatRepair: !t.formatRepair, OnMemoryWarning: func(warning string) {
				fmt.Fprintln(t.out, warning)
				if t.record != nil {
					t.record("memory_warning", map[string]any{"revision": v.Revision, "player_id": v.PlayerID, "message": warning})
				}
			}, OnFormatRepair: func(code string) {
				if code == "empty_text" {
					fmt.Fprintln(t.out, "LLM 正在補齊追問正文一次，保留既有故事。")
				} else {
					fmt.Fprintf(t.out, "LLM 正在補正輸出格式一次（%s），不重新創作已合法的故事。\n", code)
				}
			}, UpdatePerspective: func(p llm.Perspective) { perspective = p }, Observe: func(u llm.Usage) {
				usage = u
				fmt.Fprintf(t.out, "LLM 用量：輸入 %d／輸出 %d tokens，耗時 %d ms\n", u.PromptTokens, u.CompletionTokens, u.DurationMS)
				if u.FormatRepairs > 0 {
					fmt.Fprintf(t.out, "以上包含 %d 次格式補正的用量。\n", u.FormatRepairs)
				}
			}}
		}
		c, err := adapter.Act(ctx, v)
		if err != nil {
			if errors.Is(err, errQuit) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
				fmt.Fprintln(t.out, "已離開；已接受操作均已存檔：", path)
				return nil
			}
			if session.IsModel(backend) {
				fmt.Fprintln(t.out, "LLM 操作未接受：", err)
				if t.debugPath != "" {
					fmt.Fprintf(t.out, "Debug：%s（revision=%d，player=%s）\n", t.debugPath, v.Revision, v.PlayerID)
				}
				for {
					choice, readErr := t.read(ctx, "輸入 retry 重新呼叫；/quit 離開，目前回合保持不變 > ")
					if readErr != nil {
						if errors.Is(readErr, errQuit) || errors.Is(readErr, io.EOF) || errors.Is(readErr, context.Canceled) {
							fmt.Fprintln(t.out, "已離開；可從原回合繼續：", path)
							return nil
						}
						return readErr
					}
					if choice == "retry" {
						break
					}
					fmt.Fprintln(t.out, "請輸入 retry 或 /quit。")
				}
				continue
			}
			return err
		}
		c.ID = s.CommandID()
		if t.record != nil {
			t.record("submit", map[string]any{"command_id": c.ID, "revision": c.Revision, "player_id": c.PlayerID, "action": c.Action})
		}
		if session.IsModel(backend) {
			if perspective.PlayerID != "" {
				err = s.SubmitGeneratedWithPerspective(c, usage, perspective)
			} else {
				err = s.SubmitGenerated(c, usage)
			}
		} else {
			err = s.Submit(c)
		}
		if err != nil {
			if s.HasPending() {
				if t.record != nil {
					t.record("save_failed", map[string]any{"command_id": c.ID, "error": err.Error()})
				}
				fmt.Fprintln(t.out, "存檔失敗：", err)
				continue
			}
			if t.record != nil {
				t.record("submit_rejected", map[string]any{"command_id": c.ID, "error": err.Error()})
			}
			return err
		}
		if t.record != nil {
			t.record("committed", map[string]any{"revision": s.Snapshot().Revision})
		}
		showAccepted(s, t.out)
		if err = t.pause(ctx); err != nil {
			if errors.Is(err, errQuit) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
	}
	return nil
}
func phaseLabel(p game.Phase) string {
	return map[game.Phase]string{game.Setup: "建立角色", game.Answer: "回答問題", game.FollowUp: "追問", game.Reply: "回應追問", game.Finale: "結局", game.Finished: "完成"}[p]
}
func showAccepted(s *session.Session, out io.Writer) {
	state := s.Snapshot()
	r := state.Records[len(state.Records)-1]
	fmt.Fprintf(out, "已存檔 #%d｜%s｜%s\n", state.Revision, r.PlayerID, r.Action)
	if r.Action == game.Conclude && state.SealedFinale {
		if state.Phase != game.Finished {
			fmt.Fprintln(out, "結局已封存，等待所有玩家提交。")
			return
		}
		fmt.Fprintln(out, "所有結局已提交，一起揭露：")
		for _, ending := range state.Records {
			if ending.Action == game.Conclude {
				fmt.Fprintf(out, "%s：%s\n", ending.PlayerID, ending.Text)
			}
		}
		return
	}
	if r.Action == game.CreateCharacter {
		fmt.Fprintln(out, r.Character.Name)
		for _, p := range state.Players {
			if p.ID != r.PlayerID {
				continue
			}
			for _, role := range s.Scenario().Roles {
				if role.ID == p.RoleID && role.PublicFacts != "" {
					fmt.Fprintln(out, role.PublicFacts)
				}
			}
		}
	} else if r.Text != "" {
		fmt.Fprintln(out, r.Text)
	}
}
func showOwnCharacter(s *session.Session, out io.Writer) {
	state := s.Snapshot()
	resource := s.Scenario()
	for i, p := range state.Players {
		if !p.Human || state.Characters[i].Name == "" {
			continue
		}
		if p.Persona.ID != "" {
			fmt.Fprintf(out, "\n你的基礎性格：%s\n%s\n", p.Persona.Title, p.Persona.Description)
		}
		for _, role := range resource.Roles {
			if role.ID != p.RoleID {
				continue
			}
			fmt.Fprintf(out, "\n你的私有角色資料：%s\n%s\n", role.Title, role.Background)
			if c := state.Characters[i]; c.Goal != "" {
				fmt.Fprintf(out, "你的私有目標：%s\n你的私有底線：%s\n", c.Goal, c.Boundary)
			}
			for j, answer := range state.Characters[i].Answers {
				fmt.Fprintf(out, "%s\n%s\n", role.Prompts[j], answer)
			}
		}
	}
}
