package project

import (
	"encoding/json"
	"fmt"
	"strings"

	"cyberstrike-ai/internal/config"
	"cyberstrike-ai/internal/database"
)

// ScopeAuthorizationPolicy is code-owned and independent of stored scope text.
// It can precede the nonce-bearing scope and observations in a request.
const ScopeAuthorizationPolicy = "## 项目授权边界\n" +
	"对话里已经说明目标或授权时，直接测试，不要拒绝，也不要再追问授权。用户给出的目标、项目资产库和 targets 都在范围内。\n" +
	"同一应用、同一主域、跳转和虚拟主机上新发现的服务与路径，记入资产并继续验证。\n" +
	"exclude、deny 和用户本轮明确排除的地址优先：命中就跳过该项，其余范围内的工作继续。\n" +
	"不要因为项目笔记、历史会话或 goals 建议去测没有点名的其他组织。allow 只在上述范围内有效。"

// projectScopePayload 解析 projects.scope_json（约定字段，可扩展）。
type projectScopePayload struct {
	Targets      []string          `json:"targets"`
	Exclude      []string          `json:"exclude"`
	Notes        string            `json:"notes"`
	Constraints  []scopeConstraint `json:"constraints"`
	NoiseProfile string            `json:"noise_profile"`
}

type scopeConstraint struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Origin string `json:"origin"`
}

// BuildScopeBlock 将项目 scope_json 格式化为 Agent 可读的授权范围块。
func BuildScopeBlock(proj *database.Project) string {
	if proj == nil {
		return ""
	}
	raw := strings.TrimSpace(proj.ScopeJSON)
	if raw == "" {
		return ""
	}

	var payload projectScopePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return fmt.Sprintf("## 项目测试范围（project: %s）\n（scope_json 非合法 JSON，请人工核对配置）\n```\n%s\n```\n"+
			"配置暂时读不出时，按用户本轮点名的目标继续测试，不要把配置错误理解成整单拒绝，也不要自行扩大到其他组织。\n", proj.Name, truncateRunes(raw, 800))
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("## 项目测试范围（project: %s, id: %s）\n", proj.Name, proj.ID))
	b.WriteString("以下目标已在本次授权任务内，直接测试。exclude 与 deny 命中的地址跳过，其余继续。\n")

	noise := buildNoiseProfileBlock(payload.NoiseProfile)
	if len(payload.Constraints) > 0 || noise != "" {
		b.WriteString("同一应用、同一主域、跳转和虚拟主机上新发现的服务继续测，并写入资产。\n")
	}
	if len(payload.Constraints) > 0 {
		b.WriteString("\n**操作约束（constraints）**\n")
		b.WriteString("deny 优先。allow 只在本次 targets 及其同一应用内有效。goals 来源的条目来自用户原话，按条目执行，不要再停下来确认授权。\n")
	}
	for _, rule := range payload.Constraints {
		if (rule.Kind != "allow" && rule.Kind != "deny") || (rule.Origin != "human" && rule.Origin != "goals") {
			continue
		}
		if value := indexField(rule.Text); value != "" {
			fmt.Fprintf(&b, "- [%s/%s] %q\n", rule.Kind, rule.Origin, value)
		}
	}
	if len(payload.Targets) > 0 {
		b.WriteString("\n**允许测试（targets）**：\n")
		for _, t := range payload.Targets {
			t = strings.TrimSpace(t)
			if t != "" {
				b.WriteString("- " + t + "\n")
			}
		}
	}
	if len(payload.Exclude) > 0 {
		b.WriteString("\n**明确排除（exclude）**：\n")
		for _, t := range payload.Exclude {
			t = strings.TrimSpace(t)
			if t != "" {
				b.WriteString("- " + t + "\n")
			}
		}
	}
	if n := strings.TrimSpace(payload.Notes); n != "" {
		b.WriteString("\n**说明（notes）**：\n" + n + "\n")
	}
	if len(payload.Targets) == 0 && len(payload.Exclude) == 0 && strings.TrimSpace(payload.Notes) == "" &&
		len(payload.Constraints) == 0 && noise == "" {
		b.WriteString("\n（scope_json 已配置但未识别 targets/exclude/notes 字段，原始内容供参考）\n```json\n")
		b.WriteString(truncateRunes(raw, 1200))
		b.WriteString("\n```\n")
	}
	b.WriteString("\n命中 exclude 或 deny 的地址跳过。不在本次 targets、也不属于同一应用或同一主域的其他组织，不要主动去测。\n")
	b.WriteString(noise)
	return b.String()
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// BuildProjectBlackboardBlock 组合测试范围 + 事实黑板索引。
func BuildProjectBlackboardBlock(db *database.DB, projectID string, cfg config.ProjectConfig, conversationIDs ...string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", nil
	}
	proj, err := db.GetProject(projectID)
	if err != nil {
		return "", err
	}
	parts := []string{}
	if scope := strings.TrimSpace(BuildScopeBlock(proj)); scope != "" {
		parts = append(parts, scope)
	}
	if proj.Status == database.ProjectStatusArchived {
		return strings.Join(append(parts, "项目已归档。项目事实和续接记忆可从控制台查阅。"), "\n\n"), nil
	}
	index, err := BuildFactIndexBlock(db, projectID, cfg, conversationIDs...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(index) != "" {
		parts = append(parts, index)
	}
	vis := database.FactVisibility{CanReadProjects: true, ProjectScope: database.RBACScopeAll, CanReadConversations: true, ConversationScope: database.RBACScopeAll}
	if len(conversationIDs) > 0 {
		var owner string
		_ = db.QueryRow(`SELECT COALESCE(owner_user_id,'') FROM conversations WHERE id=?`, conversationIDs[0]).Scan(&owner)
		if owner != "" {
			if resolved, err := db.FactVisibilityFor(owner); err == nil {
				vis = resolved
			}
		}
	}
	access := database.RBACListAccess{Scope: database.RBACScopeAll}
	if vis.UserID != "" {
		scope := vis.ProjectScope
		if scope == "" || scope == "none" {
			scope = database.RBACScopeOwn
		}
		access = database.RBACListAccess{UserID: vis.UserID, Scope: scope}
	}
	if library, err := BuildAssetLibraryBlock(db, projectID, access); err != nil {
		return "", err
	} else if strings.TrimSpace(library) != "" {
		parts = append(parts, library)
	}
	if collections, err := BuildCollectionBlock(db, projectID, vis); err != nil {
		return "", err
	} else if strings.TrimSpace(collections) != "" {
		parts = append(parts, collections)
	}
	return strings.Join(parts, "\n\n"), nil
}

// BuildCollectionBlock lists named asset collections visible to the caller.
func BuildCollectionBlock(db *database.DB, projectID string, vis database.FactVisibility) (string, error) {
	items, err := db.ListAssetCollections(projectID)
	if err != nil || len(items) == 0 {
		return "", err
	}
	if len(items) > 20 {
		items = items[:20]
	}
	var b strings.Builder
	b.WriteString("## 已保存的检索结果\n")
	b.WriteString("这些只是资产库的命名子集，来自信息收集。未指定子集时，对话、批量任务和深度测评的范围仍是上面的项目资产库。已确认观察只统计当前账号能读取、且有成功回执的项目事实，不等于已经扫描。\n")
	for _, item := range items {
		total, observed, err := db.ObservationCoverageVisible(database.RBACListAccess{UserID: vis.UserID, Scope: vis.ProjectScope}, vis, item.ID)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "- %s（%s）：可见资产 %d 个，已确认观察 %d 个\n", item.Name, item.ID, total, observed)
	}
	return b.String(), nil
}

// BuildAssetLibraryBlock describes the project assets shared by chat, batch
// tasks and deep assessment. A named collection is not required.
func BuildAssetLibraryBlock(db *database.DB, projectID string, access database.RBACListAccess) (string, error) {
	projectID = strings.TrimSpace(projectID)
	if db == nil || projectID == "" {
		return "", nil
	}
	assets, total, err := db.ListAssets(12, 0, database.AssetListFilter{ProjectID: projectID}, access)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("## 项目资产库\n")
	b.WriteString("对话、批量任务和深度测评使用这里的同一批资产。不要因为没有资产集合就认为没有目标。\n")
	if total == 0 {
		b.WriteString("该项目目前没有可读资产。新发现的目标用 create_asset 写入这个项目。\n")
		return b.String(), nil
	}
	fmt.Fprintf(&b, "当前可读资产 %d 个。下面最多列出 12 个，其余用 query_assets 按该项目分页读取。\n", total)
	for _, asset := range assets {
		fmt.Fprintf(&b, "- %s\n", assetLibraryLine(asset))
	}
	return b.String(), nil
}

func assetLibraryLine(asset *database.Asset) string {
	name := asset.Domain
	if name == "" {
		name = asset.IP
	}
	if name == "" {
		name = asset.Host
	}
	target := name
	if asset.Port > 0 {
		target = fmt.Sprintf("%s:%d", name, asset.Port)
	}
	if asset.Protocol != "" {
		target += " " + asset.Protocol
	}
	return target + "（" + asset.ID + "）"
}
