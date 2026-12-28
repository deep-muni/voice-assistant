# What makes Windows start Jarvis: shortcuts, a name for Win + R, and starting at sign-in.
# Used by bin/background when Jarvis lives in WSL.
$ErrorActionPreference = 'Stop'
$JarvisShortcuts = 'Programs', 'Desktop' | ForEach-Object { Join-Path ([Environment]::GetFolderPath($_)) 'Jarvis.lnk' }
# Where Windows looks up a name typed into Win + R. It wants .exe in the name; no such file exists.
$JarvisTypedName = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\jarvis.exe'
$JarvisSignIn = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$JarvisPlace = Join-Path $env:LOCALAPPDATA 'VoiceAssistant'

function Add-JarvisShortcut($Program, $Arguments, $Icon) {
    # The icon is copied, so that it also shows while WSL is not running.
    $copied = Join-Path $JarvisPlace 'jarvis.ico'
    New-Item -ItemType Directory -Force $JarvisPlace | Out-Null
    Copy-Item -LiteralPath $Icon $copied
    $shell = New-Object -ComObject WScript.Shell
    foreach ($file in $JarvisShortcuts) {
        $link = $shell.CreateShortcut($file)
        $link.TargetPath = [Environment]::ExpandEnvironmentVariables($Program)
        $link.Arguments = $Arguments
        $link.IconLocation = $copied
        $link.Description = 'Start Jarvis'
        $link.Save()
    }
    New-Item -Force $JarvisTypedName -Value $JarvisShortcuts[0] | Out-Null
}

function Remove-JarvisShortcut {
    @($JarvisShortcuts) + $JarvisTypedName + (Join-Path $JarvisPlace 'jarvis.ico') | Where-Object { Test-Path $_ } | Remove-Item
}

function Add-JarvisSignIn($Program, $Arguments) {
    Set-ItemProperty $JarvisSignIn Jarvis "`"$Program`" $Arguments" -Type ExpandString
}

function Remove-JarvisSignIn {
    Remove-ItemProperty $JarvisSignIn Jarvis -ErrorAction SilentlyContinue
}

function Assert-JarvisSignIn {
    Get-ItemProperty $JarvisSignIn Jarvis | Out-Null
}
