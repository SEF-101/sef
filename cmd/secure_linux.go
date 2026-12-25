package cmd

import (
	"context"
	"fmt"
	"strings"
)

const adminNote = "This may ask for your password."

func secureFixFor(f finding, remote bool) (secureFix, bool) {
	switch f.Name {
	case "Firewall":
		// Whoever gets in over SSH should still be able to. Closing that is its own question.
		return secureFix{ask: "Turn on the firewall?", script: `command -v ufw >/dev/null || apt-get install -y ufw
if systemctl is-active --quiet ssh || systemctl is-active --quiet sshd || systemctl is-active --quiet ssh.socket; then
  ports=$(sshd -T 2>/dev/null | awk '$1 == "port" { print $2 }')
  for port in ${ports:-22}; do ufw allow "$port/tcp"; done
fi
ufw --force enable`}, true
	case "Auto updates":
		return secureFix{ask: "Have security fixes install by themselves?", script: `[ -e /usr/bin/unattended-upgrade ] || apt-get install -y unattended-upgrades
printf 'APT::Periodic::Update-Package-Lists "1";\nAPT::Periodic::Unattended-Upgrade "1";\n' > /etc/apt/apt.conf.d/99sef-auto-upgrades
systemctl unmask apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service
systemctl enable --now apt-daily.timer apt-daily-upgrade.timer`}, true
	case "Sign-in":
		return secureFix{ask: "Stop it from signing in by itself? Make sure you know the password first.", careful: true,
			script: `for f in ` + strings.Join(loginSettings, " ") + `; do [ -f "$f" ] && sed -i 's/^ *AutomaticLoginEnable *=.*/AutomaticLoginEnable=false/' "$f"; done; true`}, true
	case "Remote access":
		if remote || !strings.Contains(f.Value, "SSH") && !strings.Contains(f.Value, "Remote Desktop") {
			return secureFix{}, false
		}
		var lines []string
		if strings.Contains(f.Value, "SSH") {
			lines = append(lines, "systemctl disable --now ssh.socket sshd.socket 2>/dev/null; systemctl disable --now ssh sshd 2>/dev/null; true")
		}
		if strings.Contains(f.Value, "Remote Desktop") {
			lines = append(lines, "systemctl disable --now xrdp 2>/dev/null; true")
		}
		return secureFix{ask: "Turn off " + strings.TrimSuffix(f.Value, " turned on") + "? Nobody will be able to get in that way.",
			careful: true, script: strings.Join(lines, "\n")}, true
	}
	return secureFix{}, false
}

func runAsAdmin(ctx context.Context, scripts []string) error {
	if err := asAdmin(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "/bin/sh", "-c", strings.Join(scripts, "\n")); err != nil {
		return fmt.Errorf("couldn't make the changes: %w", err)
	}
	return nil
}
