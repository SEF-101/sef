# Installs sef on Windows: irm https://raw.githubusercontent.com/SEF-101/sef/main/install.ps1 | iex
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes old PowerShell downloads very slow
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $base = 'https://github.com/SEF-101/sef/releases/latest/download'
    $dir = Join-Path $env:LOCALAPPDATA 'Programs\sef'
    # PROCESSOR_ARCHITEW6432 is the real processor when PowerShell itself is 32-bit.
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $name = switch ($cpu) {
        'AMD64' { 'sef_windows_amd64.exe' }
        'ARM64' { 'sef_windows_arm64.exe' }
        default { throw "Unsupported processor: $cpu" }
    }

    # The SEF wordmark: Anton, always #5F98E7. Drawn with # ^ _ because old PowerShell
    # misreads block characters in scripts.
    if (-not $env:NO_COLOR) {
        $art = @(
            '   _####_  ####### #######'
            '  ###^^### ####^^^ ####^^^'
            '  ###_ ^^^ ####    ####'
            '   ^###_   ######  ######'
            '     ^###_ ####^^  ####^^'
            '  ###  ### ####    ####'
            '  ###__### ####___ ####'
            '   ^####^  ####### ####'
        ) -join "`n"
        $art = $art.Replace('#', [string][char]0x2588).Replace('^', [string][char]0x2580).Replace('_', [string][char]0x2584)
        if ($Host.UI.SupportsVirtualTerminal) {
            $esc = [char]27
            $blue = "${esc}[38;2;95;152;231m"
            $gray = "${esc}[38;2;124;124;136m"
            Write-Host "`n${blue}${art}`n`n${blue}S${gray}OFTWARE & ${blue}E${gray}LECTRONICS ${blue}F${gray}IRM${esc}[0m`n"
        } else {
            Write-Host "`n$art`n" -ForegroundColor Blue
            foreach ($word in 'SOFTWARE & ', 'ELECTRONICS ', 'FIRM') {
                Write-Host $word.Substring(0, 1) -ForegroundColor Blue -NoNewline
                Write-Host $word.Substring(1) -ForegroundColor DarkGray -NoNewline
            }
            Write-Host "`n"
        }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid())
    New-Item -ItemType Directory $tmp | Out-Null
    try {
        Write-Host 'Downloading sef...'
        Invoke-WebRequest "$base/$name" -OutFile "$tmp\$name" -UseBasicParsing
        Invoke-WebRequest "$base/checksums.txt" -OutFile "$tmp\checksums.txt" -UseBasicParsing
        $want = Get-Content "$tmp\checksums.txt" | ForEach-Object {
            $sum, $file = $_ -split '\s+'
            if ($file -eq $name) { $sum }
        }
        $got = (Get-FileHash "$tmp\$name" -Algorithm SHA256).Hash
        if (-not $want -or $want -ne $got) { throw 'The download does not match its checksum. Nothing was installed.' }
        $first = -not (Test-Path "$dir\sef.exe")
        New-Item -ItemType Directory $dir -Force | Out-Null
        Move-Item "$tmp\$name" "$dir\sef.exe" -Force
    } finally {
        Remove-Item $tmp -Recurse -Force
    }
    Write-Host "Installed $(& "$dir\sef.exe" --version) in $dir"

    # Edit PATH in the registry so entries like %USERPROFILE% are kept as written.
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $path = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    if (($path -split ';') -notcontains $dir) {
        $key.SetValue('Path', (@($path.TrimEnd(';'), $dir) | Where-Object { $_ }) -join ';', 'ExpandString')
        # Setting any variable this way tells Windows that the environment changed.
        [Environment]::SetEnvironmentVariable('SEF_INSTALL', '1', 'User')
        [Environment]::SetEnvironmentVariable('SEF_INSTALL', $null, 'User')
        Write-Host "Added $dir to your PATH"
    }
    $key.Close()
    if (($env:Path -split ';') -notcontains $dir) { $env:Path += ";$dir" }
    Write-Host 'To use it, type: sef'
    # The first time, show what sef can do, if a person is there to see it.
    if ($first -and -not $env:CI -and -not [Console]::IsInputRedirected -and -not [Console]::IsOutputRedirected) {
        & "$dir\sef.exe"
    }
}
