// Package bundle builds macOS application bundles: the folder layout, the
// property list, the icon and the code signature. It is plain Go and runs on
// any system, so a Linux machine or a sandboxed build can make a Mac app.
package bundle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/0xdsqr/gesso/gfx"
)

// Options describe an application.
type Options struct {
	// Name is the app's name, as Finder and the menu bar show it.
	Name string
	// ID identifies the app to the system, such as "com.example.chat".
	ID string
	// Version is up to three numbers separated by dots, "1.0" if empty.
	Version string
	// Binaries are the program built for each architecture, or already
	// universal. Several are joined into one universal program.
	Binaries [][]byte
	// Icon is the app's icon, or nil for none.
	Icon *gfx.Image
	// MenuBarOnly keeps the app out of the Dock from the moment it starts.
	MenuBarOnly bool
}

var (
	validID      = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	plistID      = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>([^<]*)</string>`)
	validVersion = regexp.MustCompile(`^\d+(\.\d+){0,2}$`)
)

func (o *Options) check() error {
	if o.Version == "" {
		o.Version = "1.0"
	}
	switch {
	case o.Name == "" || strings.ContainsAny(o.Name, "/:\x00") || strings.HasPrefix(o.Name, "."):
		return fmt.Errorf("bundle: %q cannot name an app", o.Name)
	case !validID.MatchString(o.ID):
		return fmt.Errorf("bundle: %q is not an identifier like com.example.app", o.ID)
	case !validVersion.MatchString(o.Version):
		return fmt.Errorf("bundle: %q is not a version like 1.2.3", o.Version)
	case len(o.Binaries) == 0:
		return errors.New("bundle: no program")
	}
	return nil
}

// Write makes the app in the folder dir, replacing one of the same name, and
// returns its path. It is signed ad hoc, which is enough to run it on the
// machine that made it, with the hardened runtime that notarizing needs.
func Write(dir string, o Options) (string, error) {
	if err := o.check(); err != nil {
		return "", err
	}
	app := filepath.Join(dir, o.Name+".app")
	if _, err := os.Stat(app); err == nil {
		// Only an earlier version of the same app is safe to replace.
		old, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
		if id := plistID.FindSubmatch(old); id == nil || string(id[1]) != o.ID {
			return "", fmt.Errorf("bundle: %s exists and is not an earlier version of %s", app, o.ID)
		}
	}
	var programs [][]byte
	for _, b := range o.Binaries {
		p, err := split(b)
		if err != nil {
			return "", err
		}
		programs = append(programs, p...)
	}
	info := []entry{
		{"CFBundleDevelopmentRegion", "en"},
		{"CFBundleDisplayName", o.Name},
		{"CFBundleExecutable", o.Name},
		{"CFBundleIdentifier", o.ID},
		{"CFBundleInfoDictionaryVersion", "6.0"},
		{"CFBundleName", o.Name},
		{"CFBundlePackageType", "APPL"},
		{"CFBundleShortVersionString", o.Version},
		{"CFBundleVersion", o.Version},
		{"NSHighResolutionCapable", true},
		{"NSPrincipalClass", "NSApplication"},
	}
	files := map[string][]byte{}
	if o.Icon != nil {
		icon, err := icns(o.Icon)
		if err != nil {
			return "", err
		}
		files["Resources/AppIcon.icns"] = icon
		info = append(info, entry{"CFBundleIconFile", "AppIcon"})
	}
	if o.MenuBarOnly {
		info = append(info, entry{"LSUIElement", true})
	}
	min, err := minimumSystem(programs)
	if err != nil {
		return "", err
	}
	info = append(info, entry{"LSMinimumSystemVersion", min})
	infoPlist := plist(info)
	resources := codeResources(files)

	var signed [][]byte
	for _, b := range programs {
		s, err := sign(b, o.ID, infoPlist, resources)
		if err != nil {
			return "", err
		}
		signed = append(signed, s)
	}
	program, err := universal(signed)
	if err != nil {
		return "", err
	}
	files["Info.plist"] = infoPlist
	files["_CodeSignature/CodeResources"] = resources
	files["MacOS/"+o.Name] = program

	// The app appears whole or not at all.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, ".bundle-")
	if err != nil {
		return "", err
	}
	defer remove(tmp)
	root := filepath.Join(tmp, "app")
	for name, data := range files {
		path := filepath.Join(root, "Contents", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(name, "MacOS/") {
			mode = 0o755
		}
		if err := os.WriteFile(path, data, mode); err != nil {
			return "", err
		}
	}
	old := filepath.Join(tmp, "old")
	replacing := false
	switch err := os.Rename(app, old); {
	case err == nil:
		replacing = true
	case !errors.Is(err, os.ErrNotExist):
		return "", err
	}
	if err := os.Rename(root, app); err != nil {
		if replacing {
			err = errors.Join(err, os.Rename(old, app))
		}
		return "", err
	}
	return app, nil
}

// remove deletes a folder even if parts of it are read-only, as in an app
// copied from the Nix store. What cannot be deleted is left.
func remove(dir string) {
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, _ error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(path, 0o755)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// minimumSystem returns the oldest macOS all the programs run on.
func minimumSystem(binaries [][]byte) (string, error) {
	var newest uint32
	for _, b := range binaries {
		m, err := parse(b)
		if err != nil {
			return "", err
		}
		newest = max(newest, m.minOS)
	}
	return fmt.Sprintf("%d.%d", newest>>16, newest>>8&0xFF), nil
}
