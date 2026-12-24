// gecore/excommand/excommand.go

package excommand

import "context"

type ExCommand interface {
	Name() string
	// Aliases() []string
	Description() string

	// If handled is false, resolution continues with the parent or the next registry.
	Execute(ctx context.Context, args []string) (handled bool, err error)
}

// ArgCompleter is implemented by commands that can complete their argument.
// The ESC x prompt calls CompleteArgs for the text typed after the command
// name ("language go" -> "go") and shows the result in the popup menu.
type ArgCompleter interface {
	CompleteArgs(input string) []string
}

// ArgContinuer is implemented by an ArgCompleter whose argument has more than
// one word ("workspace-set-scope mark all"). Enter on a candidate for which
// ContinueArg is true does not run the command: the candidate is written into
// the input with a space after it, and its own candidates (CompleteArgs of
// "mark ") are listed. Enter on the same candidate once it is in the input
// runs the command with it.
type ArgContinuer interface {
	ContinueArg(arg string) bool
}

// ArgConfirmer is implemented by an ArgCompleter whose candidates are only
// written into the input by Enter ("workspace-set-scope mark all"), so that
// they can be edited or looked at: Enter again (on the input as it is) runs
// the command. Without it, Enter on a candidate runs the command with it.
type ArgConfirmer interface {
	ConfirmArg() bool
}

// ArgDefaulter is implemented by an ArgCompleter that has a default argument
// ("spell-add" -> the misspelled word at the cursor). When Enter on the
// command name goes on to the argument phase, the default is written into the
// input after the name ("spell-add Foo"), where it can be edited; Enter then
// runs the command with the input as it is. An empty DefaultArg means no
// default: the input is the name and a space, as without ArgDefaulter.
type ArgDefaulter interface {
	DefaultArg() string
}

type CommandProvider interface {
	Commands() []ExCommand
}
