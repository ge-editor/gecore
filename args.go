package gecore

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/ge-editor/gecore/remote"
	"github.com/ge-editor/utils"
)

// Arguments groups
var (
	WorkSpaces []string // directory
	Switches   []string // prefix -
	Files      []string

	// WorkFiles are the workspace files given with "--work FILE" or
	// "--work=FILE" (repeatable). By convention they end in ".ge-workspace",
	// but the extension is not checked. DefaultWork is set by
	// "--default-work": restore the default workspace saved in the state
	// directory. ArgErrors collects option mistakes (for example "--work"
	// without a value); the editor reports them once it can show messages.
	WorkFiles   []string
	DefaultWork bool
	ArgErrors   []string

	// ShowVersion is set by "--version": the editor prints its version and
	// exits without starting (the other arguments are ignored, and standard
	// input is not read).
	ShowVersion bool

	// FilePositions[i] is where the cursor starts in Files[i], from
	// "ge +LINE main.go" or "ge +LINE:COLUMN main.go". Same length as Files;
	// the zero value means "not specified". StdinPosition is the same for
	// the stdin buffer ("cat f | ge +LINE", "ge +LINE -").
	FilePositions []FilePosition
	StdinPosition FilePosition

	// Standard input. When stdin is not a terminal ("cat file | ge",
	// "ge < file") and no file is given, or when the argument "-" is given
	// and stdin is not a terminal, init reads it completely into Stdin and
	// sets StdinRead (an empty input still gives an empty buffer).
	// StdinErr is the read error, if any; Stdin then holds what was read.
	// The editor turns it into the first buffer and clears Stdin.
	StdinRead bool
	Stdin     []byte
	StdinErr  error

	// Remote is set by "ge --remote ..." and "ge --list-instances". With
	// Enabled, the arguments below were parsed by remote.ParseArgs instead
	// of the editor rules: "--work" / "--root-tree" take a workspace /
	// root tree NAME, files go to Remote.Files (absolute), and none of the
	// other variables here are filled (see remote.ParseArgs). main() hands Remote to
	// remote.Run and exits without starting the editor.
	Remote remote.Options
)

// remoteOnlyFlags are options that mean nothing without --remote.
var remoteOnlyFlags = map[string]bool{
	"--get-buffer":           true,
	"--new-buffer-stdin":     true,
	"--replace-buffer-stdin": true,
	"--insert-stdin":         true,
}

// isRemoteMode reports whether the command line selects the remote CLI.
func isRemoteMode() bool {
	for _, a := range os.Args[1:] {
		if a == "--remote" || strings.HasPrefix(a, "--remote=") || a == "--list-instances" {
			return true
		}
	}
	return false
}

// FilePosition is a cursor position given on the command line. Line and Col
// are 1-based (Col counts characters); 0 means not specified.
type FilePosition struct {
	Line, Col int
}

// parsePosition parses "+LINE" and "+LINE:COLUMN" (both >= 1).
func parsePosition(arg string) (FilePosition, bool) {
	s, ok := strings.CutPrefix(arg, "+")
	if !ok {
		return FilePosition{}, false
	}
	lineStr, colStr, hasCol := strings.Cut(s, ":")
	line, err := strconv.Atoi(lineStr)
	if err != nil || line < 1 {
		return FilePosition{}, false
	}
	pos := FilePosition{Line: line}
	if hasCol {
		col, err := strconv.Atoi(colStr)
		if err != nil || col < 1 {
			return FilePosition{}, false
		}
		pos.Col = col
	}
	return pos, true
}

func init() {
	// Parese arguments
	explicitStdin := false
	var pending FilePosition // "+LINE[:COLUMN]" applies to the next file (or "-")
	remoteMode := isRemoteMode()
	if remoteMode {
		// The command line belongs to the remote client (the same parser as
		// the ge-remote command). Standard input is read by the client, only
		// for the *-stdin options.
		Remote = remote.ParseArgs(os.Args[1:])
		return
	}
	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		if arg == "--version" {
			ShowVersion = true
		} else if arg == "--default-work" {
			DefaultWork = true
		} else if arg == "--work" {
			// The next argument is the workspace file, even if it looks like
			// an option or a directory.
			if i+1 < len(os.Args) {
				i++
				WorkFiles = append(WorkFiles, os.Args[i])
			} else {
				ArgErrors = append(ArgErrors, "--work requires a workspace file")
			}
		} else if arg == utils.ExecutableNameOption {
			// "--exe-name NAME": the name that the directories of the
			// settings and the state are named after, in place of the name of
			// the executable file. It is read by the utils package (see
			// utils.ExecutableNameOverride); here it is only taken out of
			// the arguments, with its value, and checked.
			if i+1 < len(os.Args) {
				i++
				if err := utils.ValidateExecutableName(os.Args[i]); err != nil {
					ArgErrors = append(ArgErrors, utils.ExecutableNameOption+": "+err.Error())
				}
			} else {
				ArgErrors = append(ArgErrors, utils.ExecutableNameOption+" requires a name")
			}
		} else if v, ok := strings.CutPrefix(arg, utils.ExecutableNameOption+"="); ok {
			if err := utils.ValidateExecutableName(v); err != nil {
				ArgErrors = append(ArgErrors, utils.ExecutableNameOption+": "+err.Error())
			}
		} else if v, ok := strings.CutPrefix(arg, "--work="); ok {
			if v == "" {
				ArgErrors = append(ArgErrors, "--work= requires a workspace file")
			} else {
				WorkFiles = append(WorkFiles, v)
			}
		} else if pos, ok := parsePosition(arg); ok {
			pending = pos
		} else if arg == "-" {
			explicitStdin = true
			StdinPosition, pending = pending, FilePosition{}
		} else if remoteOnlyFlags[arg] {
			ArgErrors = append(ArgErrors, arg+" requires --remote")
		} else if arg == "--root-tree" || strings.HasPrefix(arg, "--root-tree=") {
			ArgErrors = append(ArgErrors, "--root-tree requires --remote")
			if arg == "--root-tree" && i+1 < len(os.Args) {
				i++ // its value is not a file
			}
		} else if info, err := os.Stat(arg); err == nil && info.IsDir() {
			WorkSpaces = append(WorkSpaces, arg)
		} else if strings.HasPrefix(arg, "-") {
			Switches = append(Switches, arg)
		} else {
			Files = append(Files, arg)
			FilePositions = append(FilePositions, pending)
			pending = FilePosition{}
		}
	}
	if StdinPosition.Line == 0 {
		StdinPosition = pending // trailing "+LINE": for the stdin buffer
	}

	if ShowVersion {
		return // nothing is opened: standard input is left alone
	}
	if (explicitStdin || len(Files) == 0) && stdinIsNotTerminal() {
		StdinRead = true
		Stdin, StdinErr = io.ReadAll(os.Stdin)
	}
}

// stdinIsNotTerminal reports whether stdin is a pipe or a file. A terminal
// (and /dev/null) is a character device, so an interactive start never blocks
// here.
func stdinIsNotTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice == 0
}
