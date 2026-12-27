// Command bront supplies search and recovery for the Bront Rex extension.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/hagmonk/bront/internal/fork"
	"github.com/hagmonk/bront/internal/grep"
	"github.com/hagmonk/bront/internal/install"
	"github.com/hagmonk/bront/internal/recovery"
	"github.com/hagmonk/bront/internal/recovery/rexcli"
	"github.com/hagmonk/bront/lua"
)

var version = "dev"

const usage = `Bront for Rex

  bront install                 Install or upgrade on this Rex server
  bront preferences             Open the settings editor
  bront settings [name=value …] Print or change settings as JSON
  bront uninstall               Unregister Bront and keep the files
  bront version                 Print release version
  bront lua                     Print the self-contained Rex module
  bront grep [--pick] [options] [query]
  bront fork --agent agy|hermes --parent ID --cwd DIR
  bront identify --session ID --block ID
  bront recover audit | snapshot | daemon | restore

Run bront grep -h or bront recover -h for details.`

func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "--rex-cli" {
		if len(args) < 3 || !filepath.IsAbs(args[1]) {
			return errors.New("--rex-cli requires an absolute path and a command")
		}
		ctx = rexcli.WithBinary(ctx, args[1])
		args = args[2:]
	}
	if len(args) == 0 {
		fmt.Println(usage)
		return nil
	}
	switch args[0] {
	case "version", "--version":
		fmt.Println(version)
		return nil
	case "install", "uninstall", "settings", "preferences", "reorder-mode":
		return install.Run(ctx, args)
	case "lua":
		return lua.Write(os.Stdout)
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	case "fork":
		return fork.Run(ctx, args[1:])
	case "grep":
		return grep.Run(ctx, args[1:])
	case "identify", "recover":
		return recovery.Run(ctx, args)
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return
	case errors.Is(err, grep.ErrNoMatches):
		os.Exit(1)
	case errors.Is(err, context.Canceled):
		os.Exit(130)
	default:
		fmt.Fprintln(os.Stderr, "bront:", err)
		os.Exit(2)
	}
}
