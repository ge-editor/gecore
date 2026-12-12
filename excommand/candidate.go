package excommand

// Candidate is a completion result for an extended command.
type Candidate struct {
	Value string
	// Description    string
	Command        ExCommand
	MatchedIndexes []int
	Score          int // the rank of the match (utils.MatchRank): smaller is better
}
