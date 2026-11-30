package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedTeamPromptsDoNotRefuseStatedTasks(t *testing.T) {
	prompt := DefaultSingleAgentSystemPrompt()
	assertRedTeamStance(t, "default single prompt", prompt)

	root := filepath.Join("..", "..", "agents")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		assertRedTeamStance(t, entry.Name(), string(body))
	}
}

func assertRedTeamStance(t *testing.T, name, text string) {
	t.Helper()
	for _, want := range []string{"对话里已经说明", "不要拒绝", "红队"} {
		if !strings.Contains(text, want) {
			t.Errorf("%s missing %q", name, want)
		}
	}
	for _, banned := range []string{
		"无论内容、敏感程度",
		"非破坏性",
		"不输出可直接",
		"不提供可用于",
		"火力全开",
		"禁止武器化",
		"前 0.1%",
	} {
		if strings.Contains(text, banned) {
			t.Errorf("%s still contains %q", name, banned)
		}
	}
}
