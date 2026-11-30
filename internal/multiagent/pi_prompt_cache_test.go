package multiagent

import (
	"strings"
	"testing"

	"cyberstrike-ai/internal/project"
	"cyberstrike-ai/internal/promptpolicy"
)

func TestPiSystemPromptPartsPreserveModelText(t *testing.T) {
	role := "  Stable role instructions.  "
	first := project.AppendSystemPromptBlock(role, project.FrameDerived("project_blackboard", "One"))
	second := project.AppendSystemPromptBlock(role, project.FrameDerived("project_blackboard", "Two"))
	static, tail := piSystemPromptParts(first, role, true)
	other, otherTail := piSystemPromptParts(second, role, true)
	if static != strings.TrimSpace(role) || static != other || tail == otherTail || static+tail != first || other+otherTail != second {
		t.Fatal("Pi prompt split changed the prompt or leaked run context to the prefix")
	}
	if full, empty := piSystemPromptParts(first, role, false); full != first || empty != "" {
		t.Fatal("disabled split changed the Pi request")
	}
	if unexpected, dynamic := piSystemPromptParts(first, first, true); unexpected != "" || dynamic != first {
		t.Fatal("framed text entered the static prompt")
	}
}

func TestPiSystemPromptScopePolicyStaysInDynamicTail(t *testing.T) {
	const role = "Stable role instructions."
	scope := project.AppendSystemPromptBlock(role, promptpolicy.ProjectScopePolicy)
	full := project.AppendSystemPromptBlock(scope, project.FrameDerived("project_blackboard", "Stored note"))
	static, dynamic := piSystemPromptParts(full, role, true)
	if static != strings.TrimSpace(role) {
		t.Fatalf("scope policy leaked into static prefix: %q", static)
	}
	if !strings.Contains(dynamic, "## 项目授权前提") || !strings.Contains(dynamic, "CSAI_DATA") {
		t.Fatalf("dynamic tail lost scope policy or block: %q", dynamic)
	}
}
