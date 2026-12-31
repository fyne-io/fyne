package app

import (
	"flag"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

// FileArguments returns the command line arguments that ask this app to open something.
// Fyne never parses flags, so if the developer has parsed the standard flag package we use what
// it left over. Otherwise the arguments are only used when none of them could be a flag,
// as we cannot tell the value of an unknown flag from the name of a file.
func FileArguments() []string {
	if flag.Parsed() {
		return flag.Args()
	}
	if len(os.Args) < 2 {
		return nil
	}

	return positionalArguments(os.Args[1:])
}

// URIsFromArguments converts command line arguments to the URIs they refer to.
// An argument may be a URI, as a desktop launcher can pass, or the path to a file which is
// resolved from the current directory. Arguments that cannot be understood are skipped.
func URIsFromArguments(args []string) []fyne.URI {
	var uris []fyne.URI
	for _, arg := range args {
		if arg == "" {
			continue
		}

		if strings.Contains(arg, "://") {
			u, err := storage.ParseURI(arg)
			if err != nil {
				fyne.LogError("Could not parse URI to open: "+arg, err)
				continue
			}
			uris = append(uris, u)
			continue
		}

		path, err := filepath.Abs(arg)
		if err != nil {
			fyne.LogError("Could not find path to open: "+arg, err)
			continue
		}
		uris = append(uris, storage.NewFileURI(path))
	}
	return uris
}

func positionalArguments(args []string) []string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return nil
		}
	}
	return args
}
