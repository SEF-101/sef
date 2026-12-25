package cmd

import (
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

//go:embed report.html
var reportHTML string

var reportTemplate = template.Must(template.New("report").Parse(reportHTML))

type reportData struct {
	// Wordmark is the outline of the logo.
	Wordmark string
	Title    string
	Client   string
	Date     string
	Summary  string
	// Done is only in tune-up reports.
	Done []string
	// Changes are from a tune-up, or since an earlier checkup.
	Changes      []change
	ChangesTitle string
	Fix          []finding
	Groups       []reportGroup
}

// change is a finding that a tune-up made different.
type change struct{ Name, Before, After string }

type reportGroup struct {
	Title string
	Rows  []finding
}

// Label and Class are how the report shows a finding's status.
func (f finding) Label() string {
	return [...]string{"Good", "Needs attention", "Fix now", "", "Not checked"}[f.Status]
}

func (f finding) Class() string {
	return [...]string{"good", "warn", "bad", "info", "unknown"}[f.Status]
}

func init() {
	o := checkupOptions{by: "report", save: true}
	report := &cobra.Command{
		Use:     "report",
		Short:   "Save a checkup as a SEF-branded page. The same as sef checkup --save",
		Example: "  sef report --client \"Pat Lee\" --net",
		Args:    cobra.NoArgs,
		Hidden:  true, // it still works for whoever is used to it
		RunE:    func(cmd *cobra.Command, args []string) error { return runCheckup(cmd, o) },
	}
	pageFlags(report, &o)
	rootCmd.AddCommand(report)
}

func newReport(client string, now time.Time, groups []reportGroup) reportData {
	data := reportData{Wordmark: wordmarkPath(), Title: "Computer checkup", Client: client, ChangesTitle: "Before and after", Date: now.Format("January 2, 2006")}
	var all []finding
	for _, g := range groups {
		var public []finding
		for _, f := range g.Rows {
			if f.Private {
				continue
			}
			public = append(public, f)
			// The most urgent go first.
			if f.Status == bad {
				data.Fix = append(data.Fix, f)
			}
		}
		all = append(all, public...)
		data.Groups = append(data.Groups, reportGroup{g.Title, public})
	}
	for _, f := range all {
		if f.Status == warn {
			data.Fix = append(data.Fix, f)
		}
	}
	data.Summary = summary(all)
	return data
}

// saveReport writes the page without ever replacing an existing file.
func saveReport(path string, data reportData) (string, error) {
	var page strings.Builder
	if err := reportTemplate.Execute(&page, data); err != nil {
		return "", err
	}
	named := path != ""
	if !named {
		path = "sef-report-" + time.Now().Format("2006-01-02") + ".html"
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	base := strings.TrimSuffix(path, ".html")
	for n := 2; ; n++ {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) && !named {
			path = fmt.Sprintf("%s-%d.html", base, n)
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = file.WriteString(page.String())
		return path, errors.Join(err, file.Close())
	}
}

func openFile(path string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Run()
	}
	if runtime.GOOS == "linux" {
		return exec.Command("xdg-open", path).Run()
	}
	return exec.Command("open", path).Run()
}
