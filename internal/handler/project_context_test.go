package handler

import (
	"path/filepath"
	"strings"
	"testing"

	"cyberstrike-ai/internal/config"
	"cyberstrike-ai/internal/database"
	"cyberstrike-ai/internal/promptpolicy"
	"go.uber.org/zap"
)

func TestProjectContextCarriesScopePolicyOutsideEnvelope(t *testing.T) {
	db, err := database.NewDB(filepath.Join(t.TempDir(), "scope.db"), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	proj, err := db.CreateProject(&database.Project{
		Name:      "demo engagement",
		ScopeJSON: `{"targets":["demo.example.test"]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	conv, err := db.CreateConversation("scope policy", database.ConversationCreateMeta{ProjectID: proj.ID})
	if err != nil {
		t.Fatal(err)
	}

	h := &AgentHandler{
		db:     db,
		config: &config.Config{Project: config.ProjectConfig{Enabled: true}},
		logger: zap.NewNop(),
	}
	block := h.projectBlackboardBlock(conv.ID)
	if !strings.Contains(block, promptpolicy.ProjectScopePolicy) {
		t.Fatalf("project context must carry the code-owned scope policy, got %q", block)
	}
	if !strings.Contains(block, "demo.example.test") {
		t.Fatalf("project context lost the operator-declared targets, got %q", block)
	}
	policyAt := strings.Index(block, "## 项目授权前提")
	envelopeAt := strings.Index(block, "[[CSAI_DATA nonce=")
	if policyAt < 0 || envelopeAt >= 0 && policyAt > envelopeAt {
		t.Fatalf("scope policy must sit outside the data envelope: policy=%d envelope=%d", policyAt, envelopeAt)
	}
}
