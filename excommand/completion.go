package excommand

import (
	"sort"
	"strings"

	"github.com/ge-editor/utils"
)

// Complete returns the command names that match input (utils.MatchRank,
// case-insensitive): the names that are input or start with it first, then
// those that have it at the start of a word ("sym" for lsp-document-symbols),
// anywhere, and by the initials of their words ("lds"). The characters that
// are only scattered in a name do not match. Among the same rank the names
// are sorted, so completion order is stable even when global commands come
// from a map.
func Complete(commands []ExCommand, input string) []Candidate {
	seen := make(map[string]struct{})
	var candidates []Candidate

	for _, cmd := range Candidates(commands) {
		if cmd == nil {
			continue
		}

		if cmd.Name() == "" {
			continue
		}

		key := strings.ToLower(cmd.Name())
		if _, ok := seen[key]; ok {
			continue
		}
		r := utils.MatchRank(cmd.Name(), input)
		if r < 0 {
			continue
		}

		seen[key] = struct{}{}
		candidates = append(candidates, Candidate{
			Value: cmd.Name(),
			// Description:    cmd.Description(),
			Command:        cmd,
			MatchedIndexes: matchingIndexes(cmd.Name(), input),
			Score:          r,
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score < candidates[j].Score
		}
		return strings.ToLower(candidates[i].Value) < strings.ToLower(candidates[j].Value)
	})
	return candidates
}

func matchingIndexes(value, input string) []int {
	valueRunes := []rune(strings.ToLower(value))
	inputRunes := []rune(strings.ToLower(input))
	indexes := make([]int, 0, len(inputRunes))
	next := 0
	for _, needle := range inputRunes {
		for next < len(valueRunes) && valueRunes[next] != needle {
			next++
		}
		if next == len(valueRunes) {
			return nil
		}
		indexes = append(indexes, next)
		next++
	}
	return indexes
}
