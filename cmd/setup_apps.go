package cmd

import "strings"

// setupApp is one app sef can install. An app without a name for a system can't be
// installed on it.
type setupApp struct {
	id      string // what to type
	name    string
	group   string
	brew    string // Homebrew's name for it, on a Mac
	bundle  string // the app on a Mac, to notice copies Homebrew didn't install
	command string // for tools without an app: the program to look for
	winget  string // winget's name for it, on Windows
	linux   string // its Flathub ID, such as org.gimp.GIMP, or an apt package, which has no dots
}

// setupApps is in the order the checklist shows. Tests check that every name exists.
var setupApps = []setupApp{
	{id: "chrome", name: "Google Chrome", group: "Browsers", brew: "google-chrome", bundle: "Google Chrome", winget: "Google.Chrome", linux: "com.google.Chrome"},
	{id: "firefox", name: "Firefox", group: "Browsers", brew: "firefox", bundle: "Firefox", winget: "Mozilla.Firefox", linux: "org.mozilla.firefox"},
	{id: "brave", name: "Brave", group: "Browsers", brew: "brave-browser", bundle: "Brave Browser", winget: "Brave.Brave", linux: "com.brave.Browser"},
	{id: "edge", name: "Microsoft Edge", group: "Browsers", brew: "microsoft-edge", bundle: "Microsoft Edge", winget: "Microsoft.Edge", linux: "com.microsoft.Edge"},
	{id: "opera", name: "Opera", group: "Browsers", brew: "opera", bundle: "Opera", winget: "Opera.Opera", linux: "com.opera.Opera"},
	{id: "vivaldi", name: "Vivaldi", group: "Browsers", brew: "vivaldi", bundle: "Vivaldi", winget: "Vivaldi.Vivaldi", linux: "com.vivaldi.Vivaldi"},
	{id: "zen", name: "Zen", group: "Browsers", brew: "zen", bundle: "Zen", winget: "Zen-Team.Zen-Browser", linux: "app.zen_browser.zen"},
	{id: "tor", name: "Tor Browser", group: "Browsers", brew: "tor-browser", bundle: "Tor Browser", winget: "TorProject.TorBrowser", linux: "org.torproject.torbrowser-launcher"},

	{id: "zoom", name: "Zoom", group: "Chat and email", brew: "zoom", bundle: "zoom.us", winget: "Zoom.Zoom", linux: "us.zoom.Zoom"},
	{id: "slack", name: "Slack", group: "Chat and email", brew: "slack", bundle: "Slack", winget: "SlackTechnologies.Slack", linux: "com.slack.Slack"},
	{id: "teams", name: "Microsoft Teams", group: "Chat and email", brew: "microsoft-teams", bundle: "Microsoft Teams", winget: "Microsoft.Teams"},
	{id: "discord", name: "Discord", group: "Chat and email", brew: "discord", bundle: "Discord", winget: "Discord.Discord", linux: "com.discordapp.Discord"},
	{id: "whatsapp", name: "WhatsApp", group: "Chat and email", brew: "whatsapp", bundle: "WhatsApp"},
	{id: "telegram", name: "Telegram", group: "Chat and email", brew: "telegram", bundle: "Telegram", winget: "Telegram.TelegramDesktop", linux: "org.telegram.desktop"},
	{id: "signal", name: "Signal", group: "Chat and email", brew: "signal", bundle: "Signal", winget: "OpenWhisperSystems.Signal", linux: "org.signal.Signal"},
	{id: "thunderbird", name: "Thunderbird", group: "Chat and email", brew: "thunderbird", bundle: "Thunderbird", winget: "Mozilla.Thunderbird", linux: "org.mozilla.thunderbird"},

	{id: "office", name: "Microsoft Office", group: "Office", brew: "microsoft-office", bundle: "Microsoft Word", winget: "Microsoft.Office"},
	{id: "libreoffice", name: "LibreOffice", group: "Office", brew: "libreoffice", bundle: "LibreOffice", winget: "TheDocumentFoundation.LibreOffice", linux: "org.libreoffice.LibreOffice"},
	{id: "onlyoffice", name: "ONLYOFFICE", group: "Office", brew: "onlyoffice", bundle: "ONLYOFFICE", winget: "ONLYOFFICE.DesktopEditors", linux: "org.onlyoffice.desktopeditors"},
	{id: "acrobat", name: "Acrobat Reader", group: "Office", brew: "adobe-acrobat-reader", bundle: "Adobe Acrobat Reader", winget: "Adobe.Acrobat.Reader.64-bit"},
	{id: "notion", name: "Notion", group: "Office", brew: "notion", bundle: "Notion", winget: "Notion.Notion"},
	{id: "obsidian", name: "Obsidian", group: "Office", brew: "obsidian", bundle: "Obsidian", winget: "Obsidian.Obsidian", linux: "md.obsidian.Obsidian"},
	{id: "evernote", name: "Evernote", group: "Office", brew: "evernote", bundle: "Evernote", winget: "Evernote.Evernote"},
	{id: "todoist", name: "Todoist", group: "Office", brew: "todoist-app", bundle: "Todoist", winget: "Doist.Todoist", linux: "com.todoist.Todoist"},
	{id: "grammarly", name: "Grammarly", group: "Office", brew: "grammarly-desktop", bundle: "Grammarly Desktop", winget: "Grammarly.Grammarly"},

	{id: "googledrive", name: "Google Drive", group: "Cloud files", brew: "google-drive", bundle: "Google Drive", winget: "Google.GoogleDrive"},
	{id: "dropbox", name: "Dropbox", group: "Cloud files", brew: "dropbox", bundle: "Dropbox", winget: "Dropbox.Dropbox", linux: "com.dropbox.Client"},
	{id: "onedrive", name: "OneDrive", group: "Cloud files", brew: "onedrive", bundle: "OneDrive", winget: "Microsoft.OneDrive"},
	{id: "box", name: "Box Drive", group: "Cloud files", brew: "box-drive", bundle: "Box", winget: "Box.Box"},
	{id: "nextcloud", name: "Nextcloud", group: "Cloud files", brew: "nextcloud", bundle: "Nextcloud", winget: "Nextcloud.NextcloudDesktop", linux: "com.nextcloud.desktopclient.nextcloud"},

	{id: "1password", name: "1Password", group: "Security", brew: "1password", bundle: "1Password", winget: "AgileBits.1Password", linux: "com.onepassword.OnePassword"},
	{id: "bitwarden", name: "Bitwarden", group: "Security", brew: "bitwarden", bundle: "Bitwarden", winget: "Bitwarden.Bitwarden", linux: "com.bitwarden.desktop"},
	{id: "protonpass", name: "Proton Pass", group: "Security", brew: "proton-pass", bundle: "Proton Pass", winget: "Proton.ProtonPass", linux: "me.proton.Pass"},
	{id: "keepassxc", name: "KeePassXC", group: "Security", brew: "keepassxc", bundle: "KeePassXC", winget: "KeePassXCTeam.KeePassXC", linux: "org.keepassxc.KeePassXC"},
	{id: "malwarebytes", name: "Malwarebytes", group: "Security", brew: "malwarebytes", bundle: "Malwarebytes", winget: "Malwarebytes.Malwarebytes"},
	{id: "protonvpn", name: "Proton VPN", group: "Security", brew: "protonvpn", bundle: "ProtonVPN", winget: "Proton.ProtonVPN", linux: "com.protonvpn.www"},
	{id: "nordvpn", name: "NordVPN", group: "Security", brew: "nordvpn", bundle: "NordVPN", winget: "NordSecurity.NordVPN"},
	{id: "tailscale", name: "Tailscale", group: "Security", brew: "tailscale-app", bundle: "Tailscale", winget: "Tailscale.Tailscale"},

	{id: "vlc", name: "VLC", group: "Music and video", brew: "vlc", bundle: "VLC", winget: "VideoLAN.VLC", linux: "org.videolan.VLC"},
	{id: "spotify", name: "Spotify", group: "Music and video", brew: "spotify", bundle: "Spotify", winget: "Spotify.Spotify", linux: "com.spotify.Client"},
	{id: "itunes", name: "iTunes", group: "Music and video", winget: "Apple.iTunes"},
	{id: "iina", name: "IINA", group: "Music and video", brew: "iina", bundle: "IINA"},
	{id: "plex", name: "Plex", group: "Music and video", brew: "plex", bundle: "Plex", winget: "Plex.Plex", linux: "tv.plex.PlexDesktop"},
	{id: "kodi", name: "Kodi", group: "Music and video", brew: "kodi", bundle: "Kodi", winget: "XBMCFoundation.Kodi", linux: "tv.kodi.Kodi"},
	{id: "obs", name: "OBS Studio", group: "Music and video", brew: "obs", bundle: "OBS", winget: "OBSProject.OBSStudio", linux: "com.obsproject.Studio"},
	{id: "audacity", name: "Audacity", group: "Music and video", brew: "audacity", bundle: "Audacity 4", winget: "Audacity.Audacity", linux: "org.audacityteam.Audacity"},
	{id: "handbrake", name: "HandBrake", group: "Music and video", brew: "handbrake-app", bundle: "HandBrake", winget: "HandBrake.HandBrake", linux: "fr.handbrake.ghb"},
	{id: "ffmpeg", name: "ffmpeg", group: "Music and video", brew: "ffmpeg", command: "ffmpeg", winget: "Gyan.FFmpeg", linux: "ffmpeg"},
	{id: "heic", name: "HEIC photo support", group: "Music and video", linux: "libheif-examples"},
	{id: "ocr", name: "Text reading", group: "Music and video", command: "tesseract", linux: "tesseract-ocr"},

	{id: "figma", name: "Figma", group: "Design", brew: "figma", bundle: "Figma", winget: "Figma.Figma"},
	{id: "canva", name: "Canva", group: "Design", brew: "canva", bundle: "Canva", winget: "Canva.Canva"},
	{id: "gimp", name: "GIMP", group: "Design", brew: "gimp", bundle: "GIMP", winget: "GIMP.GIMP.3", linux: "org.gimp.GIMP"},
	{id: "inkscape", name: "Inkscape", group: "Design", brew: "inkscape", bundle: "Inkscape", winget: "Inkscape.Inkscape", linux: "org.inkscape.Inkscape"},
	{id: "krita", name: "Krita", group: "Design", brew: "krita", bundle: "Krita", winget: "KDE.Krita", linux: "org.kde.krita"},
	{id: "blender", name: "Blender", group: "Design", brew: "blender", bundle: "Blender", winget: "BlenderFoundation.Blender", linux: "org.blender.Blender"},
	{id: "paintnet", name: "Paint.NET", group: "Design", winget: "dotPDN.PaintDotNet"},
	{id: "irfanview", name: "IrfanView", group: "Design", winget: "IrfanSkiljan.IrfanView"},

	{id: "7zip", name: "7-Zip", group: "Tools", winget: "7zip.7zip"},
	{id: "winrar", name: "WinRAR", group: "Tools", winget: "RARLab.WinRAR"},
	{id: "powertoys", name: "PowerToys", group: "Tools", winget: "Microsoft.PowerToys"},
	{id: "everything", name: "Everything", group: "Tools", winget: "voidtools.Everything"},
	{id: "wiztree", name: "WizTree", group: "Tools", winget: "AntibodySoftware.WizTree"},
	{id: "sharex", name: "ShareX", group: "Tools", winget: "ShareX.ShareX"},
	{id: "hwmonitor", name: "HWMonitor", group: "Tools", winget: "CPUID.HWMonitor"},
	{id: "crystaldiskinfo", name: "CrystalDiskInfo", group: "Tools", winget: "CrystalDewWorld.CrystalDiskInfo"},
	{id: "revo", name: "Revo Uninstaller", group: "Tools", winget: "RevoUninstaller.RevoUninstaller"},
	{id: "rufus", name: "Rufus", group: "Tools", winget: "Rufus.Rufus"},
	{id: "keka", name: "Keka", group: "Tools", brew: "keka", bundle: "Keka"},
	{id: "unarchiver", name: "The Unarchiver", group: "Tools", brew: "the-unarchiver", bundle: "The Unarchiver"},
	{id: "rectangle", name: "Rectangle", group: "Tools", brew: "rectangle", bundle: "Rectangle"},
	{id: "raycast", name: "Raycast", group: "Tools", brew: "raycast", bundle: "Raycast"},
	{id: "alttab", name: "AltTab", group: "Tools", brew: "alt-tab", bundle: "AltTab"},
	{id: "maccy", name: "Maccy", group: "Tools", brew: "maccy", bundle: "Maccy"},
	{id: "stats", name: "Stats", group: "Tools", brew: "stats", bundle: "Stats"},
	{id: "appcleaner", name: "AppCleaner", group: "Tools", brew: "appcleaner", bundle: "AppCleaner"},
	{id: "onyx", name: "OnyX", group: "Tools", brew: "onyx", bundle: "OnyX"},
	{id: "teamviewer", name: "TeamViewer", group: "Tools", brew: "teamviewer", bundle: "TeamViewer", winget: "TeamViewer.TeamViewer"},
	{id: "anydesk", name: "AnyDesk", group: "Tools", brew: "anydesk", bundle: "AnyDesk", winget: "AnyDesk.AnyDesk", linux: "com.anydesk.Anydesk"},
	{id: "rustdesk", name: "RustDesk", group: "Tools", brew: "rustdesk", bundle: "RustDesk", linux: "com.rustdesk.RustDesk"},
	{id: "etcher", name: "Etcher", group: "Tools", brew: "etcher", bundle: "balenaEtcher", winget: "Balena.Etcher"},
	{id: "logi", name: "Logi Options+", group: "Tools", brew: "logi-options+", bundle: "logioptionsplus", winget: "Logitech.OptionsPlus"},
	{id: "streamdeck", name: "Stream Deck", group: "Tools", brew: "elgato-stream-deck", bundle: "Elgato Stream Deck", winget: "Elgato.StreamDeck"},

	{id: "vscode", name: "VS Code", group: "Code", brew: "visual-studio-code", bundle: "Visual Studio Code", winget: "Microsoft.VisualStudioCode", linux: "com.visualstudio.code"},
	{id: "cursor", name: "Cursor", group: "Code", winget: "Anysphere.Cursor"},
	{id: "zed", name: "Zed", group: "Code", brew: "zed", bundle: "Zed", winget: "ZedIndustries.Zed", linux: "dev.zed.Zed"},
	{id: "sublime", name: "Sublime Text", group: "Code", brew: "sublime-text", bundle: "Sublime Text", winget: "SublimeHQ.SublimeText.4", linux: "com.sublimehq.SublimeText"},
	{id: "notepadpp", name: "Notepad++", group: "Code", winget: "Notepad++.Notepad++"},
	{id: "claude", name: "Claude", group: "Code", brew: "claude", bundle: "Claude", winget: "Anthropic.Claude"},
	{id: "chatgpt", name: "ChatGPT", group: "Code", brew: "chatgpt", bundle: "ChatGPT"},
	{id: "github", name: "GitHub Desktop", group: "Code", brew: "github", bundle: "GitHub Desktop", winget: "GitHub.GitHubDesktop"},
	{id: "docker", name: "Docker Desktop", group: "Code", brew: "docker-desktop", bundle: "Docker", winget: "Docker.DockerDesktop"},
	{id: "iterm", name: "iTerm", group: "Code", brew: "iterm2", bundle: "iTerm"},
	{id: "warp", name: "Warp", group: "Code", brew: "warp", bundle: "Warp"},
	{id: "postman", name: "Postman", group: "Code", brew: "postman", bundle: "Postman", winget: "Postman.Postman", linux: "com.getpostman.Postman"},
	{id: "dbeaver", name: "DBeaver", group: "Code", brew: "dbeaver-community", bundle: "DBeaver", winget: "DBeaver.DBeaver.Community", linux: "io.dbeaver.DBeaverCommunity"},
	{id: "tableplus", name: "TablePlus", group: "Code", brew: "tableplus", bundle: "TablePlus", winget: "TablePlus.TablePlus"},
	{id: "jetbrains", name: "JetBrains Toolbox", group: "Code", brew: "jetbrains-toolbox", bundle: "JetBrains Toolbox", winget: "JetBrains.Toolbox"},
	{id: "androidstudio", name: "Android Studio", group: "Code", brew: "android-studio", bundle: "Android Studio", winget: "Google.AndroidStudio", linux: "com.google.AndroidStudio"},
	{id: "git", name: "Git", group: "Code", winget: "Git.Git", linux: "git"},
	{id: "gh", name: "GitHub CLI", group: "Code", brew: "gh", command: "gh", winget: "GitHub.cli", linux: "gh"},
	{id: "node", name: "Node.js", group: "Code", brew: "node", command: "node", winget: "OpenJS.NodeJS.LTS", linux: "nodejs"},
	{id: "python", name: "Python", group: "Code", brew: "python@3.14", command: "python3.14", winget: "Python.Python.3.14", linux: "python3"},
	{id: "go", name: "Go", group: "Code", brew: "go", command: "go", winget: "GoLang.Go", linux: "golang-go"},
	{id: "putty", name: "PuTTY", group: "Code", winget: "PuTTY.PuTTY", linux: "putty"},
	{id: "winscp", name: "WinSCP", group: "Code", winget: "WinSCP.WinSCP"},

	{id: "steam", name: "Steam", group: "Games", brew: "steam", bundle: "Steam", winget: "Valve.Steam", linux: "com.valvesoftware.Steam"},
	{id: "epic", name: "Epic Games", group: "Games", brew: "epic-games", bundle: "Epic Games Launcher", winget: "EpicGames.EpicGamesLauncher"},
	{id: "minecraft", name: "Minecraft", group: "Games", brew: "minecraft", bundle: "Minecraft", winget: "Mojang.MinecraftLauncher", linux: "com.mojang.Minecraft"},
	{id: "roblox", name: "Roblox", group: "Games", brew: "roblox", bundle: "Roblox", winget: "Roblox.Roblox"},
	{id: "gog", name: "GOG Galaxy", group: "Games", brew: "gog-galaxy", bundle: "GOG Galaxy", winget: "GOG.Galaxy"},
	{id: "ea", name: "EA app", group: "Games", brew: "ea", bundle: "EA app", winget: "ElectronicArts.EADesktop"},
	{id: "prism", name: "Prism Launcher", group: "Games", brew: "prismlauncher", bundle: "Prism Launcher", winget: "PrismLauncher.PrismLauncher", linux: "org.prismlauncher.PrismLauncher"},

	{id: "bambu", name: "Bambu Studio", group: "3D printing", brew: "bambu-studio", bundle: "BambuStudio", winget: "Bambulab.Bambustudio", linux: "com.bambulab.BambuStudio"},
	{id: "cura", name: "UltiMaker Cura", group: "3D printing", brew: "ultimaker-cura", bundle: "UltiMaker Cura", winget: "Ultimaker.Cura", linux: "com.ultimaker.cura"},
	{id: "prusaslicer", name: "PrusaSlicer", group: "3D printing", brew: "prusaslicer", bundle: "PrusaSlicer", winget: "Prusa3D.PrusaSlicer", linux: "com.prusa3d.PrusaSlicer"},
}

// onFlathub tells IDs such as org.gimp.GIMP from apt's names.
func onFlathub(id string) bool { return strings.Contains(id, ".") }
