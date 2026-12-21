// Command bundle builds a macOS application from a Go program.
//
//	go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.png ./cmd/chat
//
// It builds the package, makes Chat.app with its icon and property list, and
// signs it ad hoc, which is enough to run on the Mac that made it. All of
// that is plain Go: it needs no Apple tools and works on other systems. With
// -bin it packages programs that are already built instead.
//
// To give the app to other people, sign it with a Developer ID certificate
// from Apple and have Apple notarize it. That part needs a Mac with Xcode's
// command line tools:
//
//	xcrun notarytool store-credentials my-profile
//	go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.png \
//		-sign "Developer ID Application: You (TEAMID)" -notarize my-profile ./cmd/chat
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/0xdsqr/gesso/geom"
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/bundle"
	"github.com/0xdsqr/gesso/svg"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "bundle:", strings.TrimPrefix(err.Error(), "bundle: "))
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	var (
		f        = flag.NewFlagSet("bundle", flag.ContinueOnError)
		name     = f.String("name", "", "the app's `name` (required)")
		id       = f.String("id", "", "its bundle `identifier`, such as com.example.chat (required)")
		version  = f.String("version", "1.0", "its `version`, up to three numbers")
		icon     = f.String("icon", "", "its icon, a square PNG, JPEG or SVG `file`, best at 1024 by 1024 pixels")
		out      = f.String("o", ".", "the `folder` to put the app in")
		bin      = f.String("bin", "", "package these already built `programs`, separated by commas, instead of building one")
		arch     = f.String("arch", "arm64", "the `architectures` to build for: arm64, amd64 or both, separated by a comma")
		tags     = f.String("tags", "", "build `tags`, as go build takes them")
		menuBar  = f.Bool("menubar", false, "keep the app out of the Dock, for one that lives in the menu bar")
		identity = f.String("sign", "", "sign with this `certificate` from the keychain, not ad hoc")
		notarize = f.String("notarize", "", "send the app to Apple for notarizing with this notarytool `profile`, and wait; needs -sign")
	)
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "usage: bundle -name name -id identifier [flags] package\n       bundle -name name -id identifier -bin program [flags]")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() > 1 && strings.HasPrefix(f.Arg(1), "-") {
		return fmt.Errorf("flags go before the package: move %s", f.Arg(1))
	}
	if *name == "" || *id == "" || (*bin == "") != (f.NArg() == 1) || f.NArg() > 1 {
		f.Usage()
		return flag.ErrHelp
	}
	if *notarize != "" && *identity == "" {
		return errors.New("notarizing needs a certificate: set -sign")
	}
	o := bundle.Options{Name: *name, ID: *id, Version: *version, MenuBarOnly: *menuBar}
	var err error
	if *icon != "" {
		if o.Icon, err = loadIcon(*icon); err != nil {
			return err
		}
	}
	if *bin != "" {
		for path := range strings.SplitSeq(*bin, ",") {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			o.Binaries = append(o.Binaries, b)
		}
	} else if o.Binaries, err = build(f.Arg(0), strings.Split(*arch, ","), *tags); err != nil {
		return err
	}
	app, err := bundle.Write(*out, o)
	if err != nil {
		return err
	}
	if *identity != "" {
		if err := command("codesign", "--force", "--timestamp", "--options", "runtime", "--sign", *identity, app); err != nil {
			return err
		}
	}
	if *notarize != "" {
		if err := sendToApple(app, *notarize); err != nil {
			return err
		}
	}
	fmt.Println(app)
	return nil
}

// loadIcon reads a picture, drawing an SVG at the largest size icons have.
func loadIcon(path string) (*gfx.Image, error) {
	if !strings.EqualFold(filepath.Ext(path), ".svg") {
		return gfx.LoadImage(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ic, err := svg.Parse(data)
	if err != nil {
		return nil, err
	}
	const size = 1024
	c := gfx.NewCanvas(size, size, 1)
	ic.Draw(c, geom.Rect{W: size, H: size}, gfx.Color{A: 255})
	return gfx.NewImage(c.Image()), nil
}

// build compiles the package for each architecture.
func build(pkg string, archs []string, tags string) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "bundle-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var out [][]byte
	for _, arch := range archs {
		path := filepath.Join(dir, arch)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-tags="+tags, "-o", path, pkg)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH="+arch)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("go build for %s: %w", arch, err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// sendToApple has the app notarized and attaches the result to it, so that it
// opens on a Mac that is offline.
func sendToApple(app, profile string) error {
	dir, err := os.MkdirTemp("", "bundle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	zip := filepath.Join(dir, "app.zip")
	if err := command("ditto", "-c", "-k", "--keepParent", app, zip); err != nil {
		return err
	}
	if err := command("xcrun", "notarytool", "submit", zip, "--keychain-profile", profile, "--wait"); err != nil {
		return err
	}
	return command("xcrun", "stapler", "staple", app)
}

// command runs one of the system's tools. They are named by their full path,
// since others with the same names may come first in PATH.
func command(name string, args ...string) error {
	cmd := exec.Command("/usr/bin/"+name, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
