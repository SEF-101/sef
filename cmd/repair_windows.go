package cmd

var fixes = []fix{
	{"dns", "Flush the DNS cache", []step{{command: []string{"ipconfig", "/flushdns"}}}},
	{"explorer", "Restart a stuck taskbar and File Explorer", []step{
		// Explorer may already be gone, which is often why you are here.
		{command: []string{"taskkill", "/f", "/im", "explorer.exe"}, mayFail: true},
		{command: []string{"cmd", "/c", "start", "explorer.exe"}},
	}},
	{"winget", "Refresh winget's package sources", []step{{command: []string{"winget", "source", "update"}}}},
}
