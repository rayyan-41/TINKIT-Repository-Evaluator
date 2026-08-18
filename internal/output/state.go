package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type RunState struct {
	RunNumber int `json:"run_number"`
}

func LoadRunState(tinkitDir string) (*RunState, error) {
	path := filepath.Join(tinkitDir, "state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &RunState{RunNumber: 0}, nil
		}
		return nil, fmt.Errorf("reading state.json: %w", err)
	}

	state := &RunState{}
	if err := json.Unmarshal(data, state); err != nil {
		return nil, fmt.Errorf("parsing state.json: %w", err)
	}

	return state, nil
}

func SaveRunState(tinkitDir string, state *RunState) error {
	path := filepath.Join(tinkitDir, "state.json")
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state.json: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(tinkitDir, 0755); err != nil {
		return fmt.Errorf("creating .tinkit dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing state.json: %w", err)
	}
	return nil
}

func NextRunNumber(tinkitDir string) (int, error) {
	state, err := LoadRunState(tinkitDir)
	if err != nil {
		return 0, err
	}
	state.RunNumber++
	if err := SaveRunState(tinkitDir, state); err != nil {
		return 0, err
	}
	return state.RunNumber, nil
}
