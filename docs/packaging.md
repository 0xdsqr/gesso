# Packaging a Mac app

`cmd/bundle` turns a Go program into a macOS application.

```sh
go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.svg ./cmd/chat
open Chat.app
```

It builds the package, draws the icon at every size macOS wants, writes the property list, and signs the result. All of it is gesso's own Go code, so it needs no Xcode and runs anywhere Go does: you can build a Mac app on Linux.

| Flag | What it does |
| --- | --- |
| `-name`, `-id` | The app's name, and the identifier macOS knows it by. Keep the identifier the same from one version to the next: saved settings are tied to it. |
| `-version` | Up to three numbers, `1.0` by default. |
| `-icon` | A square PNG, JPEG or SVG. Draw it at 1024 by 1024 pixels. |
| `-arch` | `arm64` (the default), `amd64`, or `arm64,amd64` for one app that runs on both. |
| `-bin` | Package programs you have already built, instead of building one. |
| `-menubar` | Keep the app out of the Dock, for one that lives in the menu bar. |
| `-o` | The folder to put the app in. |

## For your own Mac

The app is signed *ad hoc*, meaning with no certificate. It opens on the Mac that made it, and can send notifications and use the keychain. Put it in `/Applications` or `~/Applications`: macOS refuses notifications from apps in temporary folders.

Without a certificate, macOS sees each build as a different program, so it asks again for permissions such as screen recording or accessibility after you rebuild. Signing with a certificate avoids that.

It is signed with the hardened runtime, the same restrictions a notarized app has, so anything they would break shows up straight away.

## For other people

macOS blocks downloaded apps unless Apple has checked them. You need an [Apple Developer](https://developer.apple.com/programs/) account, a *Developer ID Application* certificate in your keychain, and Xcode's command line tools. Save your Apple credentials once:

```sh
xcrun notarytool store-credentials chat
```

Then add two flags:

```sh
go run github.com/0xdsqr/gesso/cmd/bundle -name Chat -id com.example.chat -icon icon.svg \
  -sign "Developer ID Application: Your Name (TEAMID)" -notarize chat ./cmd/chat
```

This signs the app with your certificate, sends it to Apple, waits for the answer, and attaches it so that the app opens offline too.

## From Nix

The flake has a function that packages any program. It runs in the sandbox, since it needs nothing from Apple:

```nix
gesso.lib.macApp pkgs {
  name = "Chat";
  id = "com.example.chat";
  icon = ./icon.svg;
  programs = [ "${chat}/bin/chat" ];
}
```

The gallery is built this way:

```sh
nix build github:0xdsqr/gesso#gallery-app
open "result/Applications/Gesso Gallery.app"
```

Signing for other people needs your keychain, which a Nix build cannot see. Give the program Nix built to `cmd/bundle` with `-bin`, `-sign` and `-notarize` instead.
