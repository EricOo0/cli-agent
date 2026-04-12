package skills

import "strings"

const promptSkillLimit = 5

func BuildPromptSnippet(index *Index) string {
	if index == nil {
		return ""
	}

	skills := index.Skills()
	if len(skills) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("Skill usage:\n")
	b.WriteString("Project skills are available under ./skills.\n")
	b.WriteString("A short list of visible skills:\n")

	limit := len(skills)
	if limit > promptSkillLimit {
		limit = promptSkillLimit
	}
	for i := 0; i < limit; i++ {
		skill := skills[i]
		b.WriteString("- ")
		b.WriteString(skill.Name)
		b.WriteString(": ")
		b.WriteString(singleLineText(skill.Description))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString("For domain-specific procedures or bundled scripts/references, use skills_list or skills_search to discover relevant skills, then use skill_load before relying on a skill's instructions. Do not assume a skill's full instructions until loaded.\n")

	if len(skills) > promptSkillLimit {
		b.WriteString("\n")
		b.WriteString("More skills are available. Use skills_list or skills_search to inspect them.\n")
	}

	return strings.TrimRight(b.String(), "\n")
}

func singleLineText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
