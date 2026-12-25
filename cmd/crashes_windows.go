package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// findCrashes reads the Windows event log.
func findCrashes(ctx context.Context, since time.Time) ([]crash, error) {
	var events []struct {
		App  string
		Kind string
		Path string
		When int64
	}
	// Event 41 is written when Windows starts and finds it never shut down. It names a
	// stop code after a blue screen, and has 0 after a power cut or a held power button.
	err := powershell(ctx, fmt.Sprintf(`
$since = [DateTimeOffset]::FromUnixTimeSeconds(%d).LocalDateTime
$apps = @(Get-WinEvent -ErrorAction SilentlyContinue -FilterHashtable @{ LogName = 'Application'; ProviderName = 'Application Error', 'Application Hang'; Id = 1000, 1002; StartTime = $since })
$whole = @(Get-WinEvent -ErrorAction SilentlyContinue -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-Kernel-Power'; Id = 41; StartTime = $since })
$list = @($apps + $whole | Where-Object { $_ } | ForEach-Object {
  $kind = 'crash'; $path = ''
  if ($_.Id -eq 1002) { $kind = 'hang' }
  if ($_.Id -eq 41) { $kind = 'power'; if ([string]$_.Properties[0].Value -ne '0') { $kind = 'blue' } }
  if ($_.Id -eq 1000 -and $_.Properties.Count -gt 10) { $path = [string]$_.Properties[10].Value }
  if ($_.Id -eq 1002 -and $_.Properties.Count -gt 5) { $path = [string]$_.Properties[5].Value }
  @{ Path = $path; App = [string]$_.Properties[0].Value; Kind = $kind; When = ([DateTimeOffset]$_.TimeCreated).ToUnixTimeSeconds() } })
ConvertTo-Json $list`, since.Unix()), &events)
	if err != nil {
		return nil, err
	}
	var found []crash
	for _, e := range events {
		c := crash{app: strings.TrimSuffix(e.App, filepath.Ext(e.App)), when: time.Unix(e.When, 0), froze: e.Kind == "hang",
			system: strings.Contains(strings.ToLower(e.Path), `:\windows\`)}
		switch e.Kind {
		case "blue":
			c.app, c.whole = "This PC (blue screen)", true
		case "power":
			c.app, c.whole = "This PC (lost power or was forced off)", true
		}
		if c.app != "" {
			found = append(found, c)
		}
	}
	return found, nil
}
