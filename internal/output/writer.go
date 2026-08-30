package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func WriteCheckOutput(path string, check *schema.TinkitCheck) error {
	return writeJSON(path, check)
}

func WriteDiffOutput(path string, diff *schema.TinkitDiff) error {
	return writeJSON(path, diff)
}

func WriteManifest(repoPath string, manifest *schema.TinkitManifest) error {
	path := filepath.Join(repoPath, "tinkit.json")
	return writeJSON(path, manifest)
}

func WriteCategoryShard(latestDir, category string, shard *schema.CategoryShard) error {
	path := filepath.Join(latestDir, category+".json")
	return writeJSON(path, shard)
}

func WriteDependenciesShard(latestDir string, shard *schema.DependenciesShard) error {
	path := filepath.Join(latestDir, "dependencies.json")
	return writeJSON(path, shard)
}

func WritePlatformsShard(latestDir string, shard *schema.PlatformsShard) error {
	path := filepath.Join(latestDir, "platforms.json")
	return writeJSON(path, shard)
}

func WriteDatabaseShard(latestDir string, shard *schema.DatabaseShard) error {
	path := filepath.Join(latestDir, "database.json")
	return writeJSON(path, shard)
}

func WriteCallGraphShard(latestDir string, shard *schema.CallGraphShard) error {
	path := filepath.Join(latestDir, "call_graph.json")
	return writeJSON(path, shard)
}

func WriteGitHistoryShard(latestDir string, shard *schema.GitHistoryShard) error {
	path := filepath.Join(latestDir, "git_history.json")
	return writeJSON(path, shard)
}

func WriteAPIShards(latestDir string, index *schema.APIIndex, shards map[string]*schema.APIShard) error {
	apiDir := filepath.Join(latestDir, "api")
	shardsDir := filepath.Join(apiDir, "shards")

	if err := os.MkdirAll(shardsDir, 0755); err != nil {
		return fmt.Errorf("creating api shards dir: %w", err)
	}

	if err := writeJSON(filepath.Join(apiDir, "_index.json"), index); err != nil {
		return err
	}

	for name, shard := range shards {
		if err := writeJSON(filepath.Join(shardsDir, name+".json"), shard); err != nil {
			return err
		}
	}

	return nil
}

// WriteCategoryIndexShards writes a sharded category as <category>/_index.json
// plus <category>/shards/*.json. The index names every shard so a consumer can
// discover them without listing the directory -- the same shape api/_index.json
// already uses. The caller supplies the index and a map of shard-name to
// arbitrary JSON-serialisable content; the function does not decide what to
// shard or how many records each shard holds.
func WriteCategoryIndexShards(latestDir, category string, index *schema.CategoryIndex, shards map[string]interface{}) error {
	catDir := filepath.Join(latestDir, category)
	shardsDir := filepath.Join(catDir, "shards")

	if err := os.MkdirAll(shardsDir, 0755); err != nil {
		return fmt.Errorf("creating %s shards dir: %w", category, err)
	}

	if err := writeJSON(filepath.Join(catDir, "_index.json"), index); err != nil {
		return err
	}

	for name, shard := range shards {
		if err := writeJSON(filepath.Join(shardsDir, name+".json"), shard); err != nil {
			return err
		}
	}

	return nil
}

func writeJSON(path string, v interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating dir for %s: %w", path, err)
	}

	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling %s: %w", path, err)
	}

	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}

	return nil
}
