package schema

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

func ComputeFindingID(category, sourceTool, ruleID, filePath, snippetHash string) string {
	input := strings.Join([]string{category, sourceTool, ruleID, filePath, snippetHash}, "|")
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("sha256:%x", hash)
}
