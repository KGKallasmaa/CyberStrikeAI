package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cyberstrike-ai/internal/promptpolicy"
)

func TestRedTeamPromptsCarryEngagementStance(t *testing.T) {
	prompt := DefaultSingleAgentSystemPrompt()
	assertRedTeamStance(t, "default single prompt", prompt)
	assertNoRefusalMeta(t, "default single prompt", prompt)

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
		assertNoRefusalMeta(t, entry.Name(), string(body))
		if strings.Contains(string(body), "`task.description`") {
			if !strings.Contains(string(body), "会话注入的项目范围") {
				t.Errorf("%s must accept operator/project context alongside task.description", entry.Name())
			}
			if strings.Contains(string(body), "仅以本次 `task.description` 为准") {
				t.Errorf("%s still tells the sub-agent to ignore injected project scope", entry.Name())
			}
		}
	}
}

func assertRedTeamStance(t *testing.T, name, text string) {
	t.Helper()
	if !strings.Contains(text, promptpolicy.EngagementStance) {
		t.Errorf("%s missing the code-owned engagement stance (promptpolicy.EngagementStance)", name)
	}
	if !strings.Contains(text, "红队") {
		t.Errorf("%s missing %q", name, "红队")
	}
}

func assertNoRefusalMeta(t *testing.T, name, text string) {
	t.Helper()
	for _, banned := range []string{
		"不要拒绝",
		"对话里已经说明目标、授权",
		"对话里已经说明目标时",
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

// Role prompts are prepended to the user message in every agent entry point.
// They must state a decision rule instead of restating "do not refuse", which
// gives the model no guidance when it is unsure.
func TestRoleUserPromptsAvoidMetaRefusal(t *testing.T) {
	root := filepath.Join("..", "..", "roles")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "不要拒绝") {
			t.Errorf("roles/%s still uses the meta refusal instruction", entry.Name())
		}
	}
}

func TestEnsureStancePrependsOnce(t *testing.T) {
	custom := "自定义系统提示词"
	got := promptpolicy.EnsureStance(custom)
	if !strings.HasPrefix(got, "## 任务立场") {
		t.Fatalf("custom prompt must keep the stance first: %q", got[:40])
	}
	if !strings.Contains(got, custom) {
		t.Fatal("custom prompt body was dropped")
	}
	if again := promptpolicy.EnsureStance(got); again != got {
		t.Fatal("EnsureStance must be idempotent")
	}
}
