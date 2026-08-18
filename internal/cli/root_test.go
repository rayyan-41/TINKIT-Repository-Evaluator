package cli

import (
	"bytes"
	"testing"
)

func TestRootCommand_HasHelp(t *testing.T) {
	buf := new(bytes.Buffer)
	rootCmd.SetOut(buf)
	rootCmd.SetArgs([]string{"--help"})

	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	output := buf.String()
	if len(output) == 0 {
		t.Fatal("expected help output, got empty string")
	}
}

func TestRootCommand_HasAllSubcommands(t *testing.T) {
	expected := []string{"init", "check", "scan", "diff", "--upgrade"}
	for _, name := range expected {
		found := false
		for _, cmd := range rootCmd.Commands() {
			if cmd.Name() == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected subcommand %q not found", name)
		}
	}
}
