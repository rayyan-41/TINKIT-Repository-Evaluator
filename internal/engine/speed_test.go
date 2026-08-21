package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rayyan-41/Tinkit/internal/config"
)

// §14 sets a budget for `check`: single-digit seconds on a repository of about
// 100k LOC, and structural classification must not meaningfully change that.
//
// The budget has been broken before and nothing noticed. The detector engine
// walked the whole tree once per rule -- about ninety times -- which took three
// minutes and seventeen seconds on a 13k-file repository. That is the class of
// regression this guards: not a few percent, but an accidental multiplication.
//
// The tree is generated rather than checked in, both because 100k LOC of
// fixture is not something to carry in a repository and because generating it
// keeps the shape honest -- many files across many directories, in several
// languages, with the manifests and imports the detectors actually look for.
const checkBudget = 9 * time.Second

func TestCheckSpeed_100kLOC(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a 100k LOC tree")
	}
	if raceEnabled {
		// The race detector slows execution several-fold, so the budget would
		// be measuring the detector rather than the code. CI runs the suite
		// with -race, which is where this would otherwise fail.
		t.Skip("timing budget is meaningless under -race")
	}

	repo := t.TempDir()
	loc := generateLargeRepo(t, repo)
	if loc < 100_000 {
		t.Fatalf("generated only %d LOC, wanted at least 100k", loc)
	}

	started := time.Now()
	check, err := RunCheck(repo, config.DefaultConfig())
	elapsed := time.Since(started)

	if err != nil {
		t.Fatalf("RunCheck: %v", err)
	}
	if check.Stats.TotalLOC < 100_000 {
		t.Fatalf("check counted %d LOC, expected at least 100k", check.Stats.TotalLOC)
	}

	t.Logf("check on %d files / %d LOC took %s (budget %s)",
		check.Stats.TotalFiles, check.Stats.TotalLOC, elapsed.Round(time.Millisecond), checkBudget)

	if elapsed > checkBudget {
		t.Errorf("check took %s, over the §14 budget of %s", elapsed.Round(time.Millisecond), checkBudget)
	}
}

// generateLargeRepo writes a synthetic repository and returns its line count.
func generateLargeRepo(t *testing.T, root string) int {
	t.Helper()

	// Manifests and framework imports, so the detectors do real work rather
	// than bailing out early on a tree they recognize nothing in.
	write(t, filepath.Join(root, "requirements.txt"), "fastapi==0.68.0\nsqlalchemy==1.4.0\n")
	write(t, filepath.Join(root, "package.json"), `{"name":"large","dependencies":{"express":"4.17.1"}}`)
	write(t, filepath.Join(root, "go.mod"), "module example.com/large\n\ngo 1.26\n")

	domains := []string{"auth", "billing", "orders", "users", "search", "reports", "admin", "inventory"}

	total := 0
	for _, domain := range domains {
		dir := filepath.Join(root, domain)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 60; i++ {
			total += write(t, filepath.Join(dir, fmt.Sprintf("module_%02d.py", i)), pythonModule(domain, i))
			total += write(t, filepath.Join(dir, fmt.Sprintf("handler_%02d.js", i)), jsModule(domain, i))
		}
	}
	return total
}

func pythonModule(domain string, n int) string {
	var b strings.Builder
	b.WriteString("from fastapi import APIRouter\n")
	b.WriteString("from sqlalchemy import Column, Integer, String\n\n")
	b.WriteString("router = APIRouter()\n\n")
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "@router.get(\"/%s/%d/item_%d\")\n", domain, n, i)
		fmt.Fprintf(&b, "async def get_%s_%d_%d(item_id: int):\n", domain, n, i)
		fmt.Fprintf(&b, "    total = item_id * %d\n", i+1)
		b.WriteString("    return {\"total\": total}\n\n")
	}
	return b.String()
}

func jsModule(domain string, n int) string {
	var b strings.Builder
	b.WriteString("const express = require('express');\n")
	b.WriteString("const router = express.Router();\n\n")
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&b, "router.post('/%s/%d/action_%d', (req, res) => {\n", domain, n, i)
		fmt.Fprintf(&b, "  const value = req.body.value * %d;\n", i+1)
		b.WriteString("  res.json({ value });\n")
		b.WriteString("});\n\n")
	}
	b.WriteString("module.exports = router;\n")
	return b.String()
}

func write(t *testing.T, path, body string) int {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return strings.Count(body, "\n")
}
