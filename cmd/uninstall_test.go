package cmd

import "testing"

func TestWithoutPathEntry(t *testing.T) {
	const dir = `C:\Users\Pat\AppData\Local\Programs\sef`
	for _, test := range []struct {
		path, want string
		found      bool
	}{
		{`%USERPROFILE%\bin;` + dir, `%USERPROFILE%\bin`, true},
		{`c:\users\pat\appdata\local\programs\SEF\;C:\Tools`, `C:\Tools`, true},
		{`C:\Tools;` + dir + `-other;`, `C:\Tools;` + dir + `-other;`, false},
		{dir, ``, true},
	} {
		if got, found := withoutPathEntry(test.path, dir); got != test.want || found != test.found {
			t.Errorf("%q: got %q, %v", test.path, got, found)
		}
	}
}
