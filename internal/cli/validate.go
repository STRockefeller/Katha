package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"katha/internal/config"
	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/scenario"
)

// validateResources is read-only and never constructs a provider client/store.
func validateResources(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(out)
	resource := fs.String("scenario", "", "要檢查的劇本 YAML")
	profile := fs.String("config", "", "要檢查的 LLM 設定 YAML")
	personas := fs.String("personas", "", "要檢查的性格池 YAML")
	count := fs.Int("players", 0, "驗證此人數與劇本是否相容，0 使用劇本下限")
	limit := fs.Int("max-turns", llm.DefaultConfig().MaxTurns, "LLM 對局一般回合安全上限")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if *resource == "" && *profile == "" && *personas == "" {
		return fmt.Errorf("請指定 -scenario、-config 或 -personas 至少一項")
	}
	var s game.Scenario
	if *resource != "" {
		var err error
		s, err = scenario.LoadFile(*resource)
		if err != nil {
			return err
		}
		n := *count
		if n == 0 {
			n = s.Players.Min
		}
		if n < s.Players.Min || n > s.Players.Max {
			return fmt.Errorf("players must be between %d and %d", s.Players.Min, s.Players.Max)
		}
		fmt.Fprintf(out, "劇本有效：%s；檢查人數：%d\n", s.Title, n)
	} else if *count != 0 {
		return fmt.Errorf("-players requires -scenario")
	}
	if *profile != "" {
		p, err := config.LoadFile(*profile)
		if err != nil {
			return err
		}
		settings := p.Settings()
		settings.MaxTurns = *limit
		if err = settings.Validate(); err != nil {
			return err
		}
		if *resource != "" {
			turns := 0
			for _, stage := range s.Stages {
				turns += stage.Turns
			}
			if s.Ending.Mode == game.FixedTurns {
				turns = s.Ending.AfterTurns
			}
			if *limit < turns {
				return fmt.Errorf("max-turns must cover the scenario's possible %d turns", turns)
			}
		}
		fmt.Fprintf(out, "LLM 設定有效：%s / %s\n", p.Provider, p.LLM.Model)
	}
	if *personas != "" {
		pool, err := config.LoadPersonasFile(*personas)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "性格池有效：%d 種性格（不限制玩家人數）\n", len(pool))
	}
	fmt.Fprintln(out, "檢查完成，未建立存檔或呼叫 API。")
	return nil
}
