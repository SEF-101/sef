#!/bin/sh
# Installs sef on a Mac or Linux: curl -fsSL https://raw.githubusercontent.com/SEF-101/sef/main/install.sh | sh
set -eu

# The SEF wordmark: Anton, always #5F98E7.
wordmark() {
	if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ]; then return; fi
	case "${COLORTERM:-}" in
		truecolor | 24bit) blue='\033[38;2;95;152;231m' gray='\033[38;2;124;124;136m' ;;
		*) blue='\033[38;5;68m' gray='\033[38;5;102m' ;; # closest in older terminals
	esac
	printf "\n$blue"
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
	printf "\n${blue}S${gray}OFTWARE & ${blue}E${gray}LECTRONICS ${blue}F${gray}IRM\033[0m\n\n"
}

# Ubuntu comes with wget but not always curl.
fetch() {
	if command -v curl >/dev/null; then curl -fsSL "$1" -o "$2"; else wget -qO "$2" "$1"; fi
}

# The first time, show what sef can do. The menu needs a person at a terminal, which
# isn't what this script itself reads from.
welcome() {
	if [ -n "$first" ] && [ -t 1 ] && [ -z "${CI:-}" ] && (: </dev/tty) 2>/dev/null; then
		"$dir/sef" </dev/tty || true
	fi
}

main() {
	base="https://github.com/SEF-101/sef/releases/latest/download"
	dir="$HOME/.local/bin"

	case "$(uname -s)" in
		Darwin) system="darwin" ;;
		Linux) system="linux" ;;
		*) echo "This installer is for Mac and Linux. On Windows, use install.ps1." >&2; exit 1 ;;
	esac
	case "$(uname -m)" in
		arm64 | aarch64) name="sef_${system}_arm64" ;;
		x86_64) name="sef_${system}_amd64" ;;
		*) echo "Unsupported kind of processor: $(uname -m)" >&2; exit 1 ;;
	esac

	wordmark
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	echo "Downloading sef..."
	fetch "$base/$name" "$tmp/$name"
	fetch "$base/checksums.txt" "$tmp/checksums.txt"
	want="$(awk -v name="$name" '$2 == name { print $1 }' "$tmp/checksums.txt")"
	if command -v sha256sum >/dev/null; then sum="sha256sum"; else sum="shasum -a 256"; fi
	got="$($sum "$tmp/$name" | awk '{ print $1 }')"
	if [ -z "$want" ] || [ "$want" != "$got" ]; then
		echo "The download does not match its checksum. Nothing was installed." >&2
		exit 1
	fi

	first=""
	if [ ! -e "$dir/sef" ]; then first=1; fi
	mkdir -p "$dir"
	chmod 755 "$tmp/$name"
	mv -f "$tmp/$name" "$dir/sef"
	echo "Installed $("$dir/sef" --version) in $dir"

	case ":$PATH:" in
		*":$dir:"*) echo "To use it, type: sef"; welcome; return ;;
	esac
	line='export PATH="$HOME/.local/bin:$PATH"'
	case "${SHELL:-}" in
		*/zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
		*/bash) if [ "$system" = "darwin" ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
		*) echo "Add $dir to your PATH to finish."; welcome; return ;;
	esac
	if ! grep -qsF "$line" "$rc"; then
		printf '\n# added by the sef installer\n%s\n' "$line" >> "$rc"
		echo "Added $dir to your PATH in $rc"
	fi
	echo "From now on, open a new terminal window and type: sef"
	welcome
}

# Wrapped in a function so a half-finished download never runs.
main
