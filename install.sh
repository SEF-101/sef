#!/bin/sh
# Installs sef on a Mac: curl -fsSL https://raw.githubusercontent.com/SEF-101/sef/main/install.sh | sh
set -eu

# The SEF wordmark: Anton, always #5F98E7.
wordmark() {
	if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ]; then return; fi
	case "${COLORTERM:-}" in
		truecolor | 24bit) printf '\n\033[38;2;95;152;231m' ;;
		*) printf '\n\033[38;5;68m' ;; # closest blue in older terminals
	esac
	cat <<'EOF'
   ▄████▄  ███████ ███████
  ███▀▀███ ████▀▀▀ ████▀▀▀
  ███▄ ▀▀▀ ████    ████
   ▀███▄   ██████  ██████
     ▀███▄ ████▀▀  ████▀▀
  ███  ███ ████    ████
  ███▄▄███ ████▄▄▄ ████
   ▀████▀  ███████ ████
EOF
	printf '\033[0m\n'
}

main() {
	base="https://github.com/SEF-101/sef/releases/latest/download"
	dir="$HOME/.local/bin"

	if [ "$(uname -s)" != "Darwin" ]; then
		echo "This installer is for Macs. On Windows, use install.ps1." >&2
		exit 1
	fi
	case "$(uname -m)" in
		arm64) name="sef_darwin_arm64" ;;
		x86_64) name="sef_darwin_amd64" ;;
		*) echo "Unsupported Mac: $(uname -m)" >&2; exit 1 ;;
	esac

	wordmark
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	echo "Downloading sef..."
	curl -fsSL "$base/$name" -o "$tmp/$name"
	curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
	want="$(awk -v name="$name" '$2 == name { print $1 }' "$tmp/checksums.txt")"
	got="$(shasum -a 256 "$tmp/$name" | awk '{ print $1 }')"
	if [ -z "$want" ] || [ "$want" != "$got" ]; then
		echo "The download does not match its checksum. Nothing was installed." >&2
		exit 1
	fi

	mkdir -p "$dir"
	chmod 755 "$tmp/$name"
	mv -f "$tmp/$name" "$dir/sef"
	echo "Installed $("$dir/sef" --version) in $dir"

	case ":$PATH:" in
		*":$dir:"*) echo "Try: sef --help"; return ;;
	esac
	line='export PATH="$HOME/.local/bin:$PATH"'
	case "${SHELL:-}" in
		*/zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
		*/bash) rc="$HOME/.bash_profile" ;;
		*) echo "Add $dir to your PATH to finish."; return ;;
	esac
	if ! grep -qsF "$line" "$rc"; then
		printf '\n# added by the sef installer\n%s\n' "$line" >> "$rc"
		echo "Added $dir to your PATH in $rc"
	fi
	echo "Open a new terminal window, then try: sef --help"
}

# Wrapped in a function so a half-finished download never runs.
main
