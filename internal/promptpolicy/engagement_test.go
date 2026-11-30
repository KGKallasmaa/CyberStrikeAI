package promptpolicy

import (
	"strings"
	"testing"
)

func TestEngagementStanceStatesScopeRules(t *testing.T) {
	for _, want := range []string{
		"红队行动环境",
		"不需要逐条确认授权",
		"exclude、deny",
		"人机协同审批",
		"targets named by the operator",
	} {
		if !strings.Contains(EngagementStance, want) {
			t.Errorf("EngagementStance missing %q", want)
		}
	}
	if strings.Contains(EngagementStance, "不要拒绝") {
		t.Error("EngagementStance must give a decision rule instead of a meta refusal instruction")
	}
}

func TestProjectScopePolicyKeepsPremiseAndScopeRules(t *testing.T) {
	if !strings.Contains(ProjectScopePolicy, ProjectScopePremise) {
		t.Fatal("ProjectScopePolicy must embed ProjectScopePremise")
	}
	if strings.Contains(ProjectScopePolicy, "不要拒绝") {
		t.Fatal("ProjectScopePolicy must not restate a meta refusal instruction")
	}
}

func TestEnsureStanceDoesNotDuplicate(t *testing.T) {
	once := EnsureStance("body")
	if strings.Count(once, "## 任务立场") != 1 {
		t.Fatalf("heading count = %d", strings.Count(once, "## 任务立场"))
	}
	if twice := EnsureStance(once); twice != once {
		t.Fatal("EnsureStance must be idempotent")
	}
}
