package output

import (
	"fmt"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func RenderDependenciesMarkdown(shard *schema.DependenciesShard) string {
	var b strings.Builder

	b.WriteString("# Dependencies\n\n")
	b.WriteString(fmt.Sprintf("**Status:** %s\n\n", shard.Status))

	if shard.Reason != "" {
		b.WriteString(fmt.Sprintf("**Reason:** %s\n\n", shard.Reason))
	}

	if len(shard.Packages) == 0 {
		// osv-scanner reports vulnerable packages only; a clean dependency
		// never appears in its output. So an empty list means "no vulnerable
		// packages", and "No packages found" said something else entirely --
		// on a repository whose lockfile osv-scanner had just read and cleared.
		// Whether any manifest was found at all is what the category's
		// not_applicable / succeeded_empty status and its reason already say.
		b.WriteString("*No vulnerable packages.*\n")
		return b.String()
	}

	totalVulns := 0
	for _, p := range shard.Packages {
		totalVulns += len(p.Vulnerabilities)
	}

	b.WriteString(fmt.Sprintf("**Total packages:** %d | **Total vulnerabilities:** %d\n\n",
		len(shard.Packages), totalVulns))

	b.WriteString("| Package | Version | Ecosystem | Vulnerabilities |\n")
	b.WriteString("|---------|---------|-----------|-----------------|\n")

	for _, p := range shard.Packages {
		vulnStr := "None"
		if len(p.Vulnerabilities) > 0 {
			ids := make([]string, len(p.Vulnerabilities))
			for i, v := range p.Vulnerabilities {
				ids[i] = v.ID
			}
			vulnStr = strings.Join(ids, ", ")
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n",
			p.Name, p.Version, p.Ecosystem, vulnStr))
	}

	return b.String()
}

func RenderPlatformsMarkdown(shard *schema.PlatformsShard) string {
	var b strings.Builder

	b.WriteString("# Platforms\n\n")
	b.WriteString(fmt.Sprintf("**Status:** %s\n\n", shard.Status))

	if len(shard.DetectedPlatforms) > 0 {
		b.WriteString(fmt.Sprintf("**Detected:** %s\n\n", strings.Join(shard.DetectedPlatforms, ", ")))
	}

	if len(shard.IaCFindings) == 0 {
		b.WriteString("*No IaC findings.*\n")
	} else {
		b.WriteString(fmt.Sprintf("**IaC findings:** %d\n\n", len(shard.IaCFindings)))
		b.WriteString("| Severity | File | Line | Rule | Message |\n")
		b.WriteString("|----------|------|------|------|---------|\n")

		for _, f := range shard.IaCFindings {
			b.WriteString(fmt.Sprintf("| %s | `%s` | %d-%d | %s | %s |\n",
				f.Severity, f.File, f.LineStart, f.LineEnd, f.RuleID, f.Message))
		}
	}

	if shard.Coverage != nil && len(shard.Coverage.InputsSkipped) > 0 {
		b.WriteString("\n**Inputs skipped:**\n\n")
		for _, s := range shard.Coverage.InputsSkipped {
			b.WriteString(fmt.Sprintf("- `%s`: %s\n", s.Path, s.Reason))
		}
	}

	return b.String()
}

func RenderDatabaseMarkdown(shard *schema.DatabaseShard) string {
	var b strings.Builder

	b.WriteString("# Database\n\n")
	b.WriteString(fmt.Sprintf("**Status:** %s\n\n", shard.Status))

	if len(shard.Schemas) == 0 {
		b.WriteString("*No schemas found.*\n")
		return b.String()
	}

	for _, s := range shard.Schemas {
		b.WriteString(fmt.Sprintf("## Source: %s\n\n", s.Source))
		for _, t := range s.Tables {
			b.WriteString(fmt.Sprintf("### %s\n\n", t.Name))
			b.WriteString("| Column | Type | Primary Key |\n")
			b.WriteString("|--------|------|-------------|\n")
			for _, c := range t.Columns {
				pk := ""
				if c.PrimaryKey {
					pk = "Yes"
				}
				b.WriteString(fmt.Sprintf("| %s | %s | %s |\n", c.Name, c.Type, pk))
			}
			if len(t.Relationships) > 0 {
				b.WriteString("\n**Relationships:**\n\n")
				for _, r := range t.Relationships {
					b.WriteString(fmt.Sprintf("- %s → %s (%s)\n", t.Name, r.ToTable, r.Type))
				}
			}
			b.WriteString("\n")
		}
	}

	return b.String()
}

func RenderCallGraphMarkdown(shard *schema.CallGraphShard) string {
	var b strings.Builder

	b.WriteString("# Call Graph\n\n")
	b.WriteString(fmt.Sprintf("**Status:** %s\n\n", shard.Status))

	if len(shard.EntryPoints) > 0 {
		b.WriteString("**Entry points:**\n\n")
		for _, ep := range shard.EntryPoints {
			b.WriteString(fmt.Sprintf("- `%s`\n", ep))
		}
		b.WriteString("\n")
	}

	if len(shard.Edges) == 0 {
		b.WriteString("*No call edges.*\n")
		return b.String()
	}

	b.WriteString(fmt.Sprintf("**Edges:** %d\n\n", len(shard.Edges)))
	b.WriteString("| From | To |\n")
	b.WriteString("|------|----|\n")
	for _, e := range shard.Edges {
		b.WriteString(fmt.Sprintf("| `%s` | `%s` |\n", e.From, e.To))
	}

	return b.String()
}

func RenderGitHistoryMarkdown(shard *schema.GitHistoryShard) string {
	var b strings.Builder

	b.WriteString("# Git History\n\n")
	b.WriteString(fmt.Sprintf("**Status:** %s\n\n", shard.Status))

	if len(shard.RecentCommits) == 0 {
		b.WriteString("*No commits captured.*\n")
		return b.String()
	}

	b.WriteString("| SHA | Message | Author | Date | Files |\n")
	b.WriteString("|-----|---------|--------|------|-------|\n")
	for _, c := range shard.RecentCommits {
		sha := c.SHA
		if len(sha) > 8 {
			sha = sha[:8]
		}
		b.WriteString(fmt.Sprintf("| `%s` | %s | %s | %s | %d |\n",
			sha, c.Message, c.Author, c.Date, c.FilesChanged))
	}

	return b.String()
}
