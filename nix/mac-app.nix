# Packages a program as a macOS application, in $out/Applications. It is signed
# ad hoc; see cmd/bundle for signing it for other people's machines.
{
  lib,
  runCommand,
  gesso,
}:
{
  # The app's name, as Finder shows it.
  name,
  # Its bundle identifier, such as com.example.chat.
  id,
  # The programs, one for each architecture the app should run on. A Go
  # package built for darwin with CGO_ENABLED=0 is one.
  programs,
  version ? "1.0",
  # A square PNG, JPEG or SVG.
  icon ? null,
  # Keeps the app out of the Dock.
  menuBarOnly ? false,
}:
runCommand "${lib.strings.sanitizeDerivationName name}-${version}"
  {
    meta.platforms = lib.platforms.darwin;
  }
  ''
    ${gesso}/bin/bundle ${
      lib.escapeShellArgs (
        [
          "-name"
          name
          "-id"
          id
          "-version"
          version
          "-bin"
          (lib.concatStringsSep "," programs)
        ]
        ++ lib.optionals (icon != null) [
          "-icon"
          "${icon}"
        ]
        ++ lib.optional menuBarOnly "-menubar"
      )
    } -o "$out/Applications"
  ''
