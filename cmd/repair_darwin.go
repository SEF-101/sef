package cmd

var fixes = []fix{
	{"dns", "Flush the DNS cache (asks for your password)", []step{
		{command: []string{"sudo", "dscacheutil", "-flushcache"}},
		{command: []string{"sudo", "killall", "-HUP", "mDNSResponder"}},
	}},
	{"dock", "Restart a stuck Dock", []step{{command: []string{"killall", "Dock"}}}},
	{"finder", "Restart a stuck Finder", []step{{command: []string{"killall", "Finder"}}}},
	{"brew", "Update Homebrew and check it for problems", []step{
		{command: []string{"brew", "update"}},
		// brew doctor exits 1 for warnings too.
		{command: []string{"brew", "doctor"}, mayFail: true},
	}},
}
