package cmd

import "os"

var fixes = []fix{
	{"dns", "Flush the DNS cache (asks for your password)", []step{{command: admin("resolvectl", "flush-caches")}}},
	{"apt", "Finish installs that broke off, and refresh the list of apps", []step{
		{command: admin("dpkg", "--configure", "-a")},
		{command: admin("apt-get", "install", "--fix-broken", "--yes")},
		{command: admin("apt-get", "update")},
	}},
}

// admin leaves out sudo for root, because Debian doesn't always have it.
func admin(command ...string) []string {
	if os.Geteuid() == 0 {
		return command
	}
	return append([]string{"sudo"}, command...)
}
