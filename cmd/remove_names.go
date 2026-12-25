package cmd

import (
	"regexp"
	"strings"
)

// versionWords end many names on Windows, as in 7-Zip 24.09 (x64 edition).
var versionWords = regexp.MustCompile(`(?i)(\s+(\(.*\)|v?\d+(\.\d+)+|version|x64|x86|64-bit|32-bit|-))+$`)

// windowsFolders are the folders an app may keep its settings in, inside AppData. Makers
// with several apps, such as Google, have a folder with one for each.
func windowsFolders(title, publisher string) []string {
	name := strings.TrimSpace(versionWords.ReplaceAllString(title, ""))
	if name == "" || strings.ContainsAny(name, `\/:*?"<>|`) || strings.Trim(name, ". ") == "" {
		return nil
	}
	maker, _, _ := strings.Cut(publisher, " ")
	maker = strings.Trim(maker, ",.")
	var folders []string
	// These hold much more than one app.
	switch strings.ToLower(name) {
	case "microsoft", "google", "packages", "programs", "temp", strings.ToLower(maker):
		if !strings.EqualFold(name, maker) || strings.EqualFold(name, "microsoft") || strings.EqualFold(name, "google") {
			return nil
		}
	}
	folders = append(folders, name)
	first, rest, several := strings.Cut(name, " ")
	if several {
		folders = append(folders, first+`\`+rest)
	}
	if maker != "" && !strings.EqualFold(first, maker) && !strings.ContainsAny(maker, `\/:*?"<>|`) {
		folders = append(folders, maker+`\`+name)
	}
	return folders
}
