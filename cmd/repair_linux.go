package cmd

var fixes = []fix{
	{"dns", "Flush the DNS cache (asks for your password)", []step{{command: []string{"sudo", "resolvectl", "flush-caches"}}}},
	{"apt", "Finish installs that broke off, and refresh the list of apps", []step{
		{command: []string{"sudo", "dpkg", "--configure", "-a"}},
		{command: []string{"sudo", "apt-get", "install", "--fix-broken", "--yes"}},
		{command: []string{"sudo", "apt-get", "update"}},
	}},
}
