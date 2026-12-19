package harnesses

/**
 * @file skill_drafts.go
 * @module go/internal/harnesses
 *
 * WHAT: Draft staging for mined skills (follow-on 8b, skill-mining
 * integration). A mined candidate that CLEARS the extraction rubric is
 * staged as a draft SKILL.md under a skills-drafts directory that is a
 * SIBLING of a served skill root — never inside the served root itself,
 * so drafts are invisible to ListSkills / the skills summary endpoint
 * until a human review promotes them.
 *
 * WHY: Promotion out of DRAFT stays review-gated (Robert's standing
 * rule from the mining program). Staging must therefore be a separate
 * write path from SkillStore.SaveSkill, which writes straight into the
 * served store.
 */

import (
	"fmt"
	"os"
	"path/filepath"
)

// StageSkillDraft writes a draft SKILL.md (same frontmatter format as
// SkillStore.SaveSkill) to draftsRoot/<id>/SKILL.md and returns the
// file path. draftsRoot is created on demand. It never touches any
// served skill root.
func StageSkillDraft(draftsRoot, id, name, description, content string) (string, error) {
	if draftsRoot == "" {
		return "", fmt.Errorf("skill draft staging: empty drafts root")
	}
	if id == "" {
		return "", fmt.Errorf("skill draft staging: empty skill id")
	}
	skillDir := filepath.Join(draftsRoot, id)
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		return "", err
	}
	filePath := filepath.Join(skillDir, "SKILL.md")
	fullContent := fmt.Sprintf(`---
name: %s
description: %s
---

%s`, name, description, content)
	if err := os.WriteFile(filePath, []byte(fullContent), 0644); err != nil {
		return "", err
	}
	return filePath, nil
}

// ListSkillDrafts returns the draft skill ids staged under draftsRoot.
// A missing drafts root is not an error: it yields an empty list.
func ListSkillDrafts(draftsRoot string) ([]string, error) {
	entries, err := os.ReadDir(draftsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}
