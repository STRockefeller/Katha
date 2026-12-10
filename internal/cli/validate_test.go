package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"katha/internal/cli"
)

func TestValidateAuthorResourcesWithoutCredentials(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	var out bytes.Buffer
	args := []string{"validate", "-scenario", "../../docs/examples/scenario.yaml", "-config", "../../docs/examples/llm.yaml", "-personas", "../../docs/examples/personas.yaml", "-players", "3"}
	if err := cli.Run(context.Background(), args, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "未建立存檔或呼叫 API") {
		t.Fatal(out.String())
	}
	if err := cli.Run(context.Background(), []string{"validate", "-config", "../../docs/examples/llm.yaml"}, strings.NewReader(""), &out); err != nil {
		t.Fatal("standalone profile validation failed", err)
	}
	if err := cli.Run(context.Background(), append(args, "-max-turns", "1"), strings.NewReader(""), &out); err == nil {
		t.Fatal("turn-limit conflict not detected")
	}
}
