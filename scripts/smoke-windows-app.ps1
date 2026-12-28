# Install a candidate NSIS installer and check that the installed app starts,
# without using real user data. Run on a disposable machine.
param([Parameter(Mandatory)][string]$Installer)

$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Datamancer'
if (Test-Path $uninstallKey) { throw 'Datamancer is already installed; use a clean machine.' }

$work = (New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()))).FullName
$setup = Start-Process -FilePath (Resolve-Path $Installer) -ArgumentList '/S' -PassThru
if (-not $setup.WaitForExit(180000)) { $setup.Kill(); throw 'The installer did not finish.' }
if ($setup.ExitCode -ne 0) { throw "The installer exited with $($setup.ExitCode)." }
$dir = (Get-ItemProperty $uninstallKey).InstallLocation.Trim('"')

foreach ($name in 'LICENSE', 'THIRD-PARTY-NOTICES.md') {
    if ((Get-FileHash (Join-Path $repo $name)).Hash -ne (Get-FileHash (Join-Path $dir "licenses\$name")).Hash) {
        throw "Installed $name differs from the repository copy."
    }
}

$config = Get-Content "$repo\src-tauri\tauri.conf.json" -Raw | ConvertFrom-Json
$info = (Get-Item (Join-Path $dir 'datamancer-backend.exe')).VersionInfo
if ($info.ProductName -ne $config.productName -or $info.ProductVersion -ne $config.version) {
    throw "Sidecar version resource is '$($info.ProductName)' '$($info.ProductVersion)'."
}

& (Join-Path $dir 'datamancer-backend.exe') run --data-dir "$work\cli" `
    --recipe "$repo\examples\monthly-customers.recipe.yaml" `
    --input "$repo\examples\monthly-customers-next.csv" --out "$work\clean.csv"
if ($LASTEXITCODE -ne 0) { throw "The installed sidecar exited with $LASTEXITCODE." }
if ((Get-Content "$work\clean.csv").Count -le 1) { throw 'The installed sidecar wrote no rows.' }

$env:DATAMANCER_DATA_DIR = "$work\app"
$app = Start-Process -FilePath (Join-Path $dir 'datamancer.exe') -PassThru
try {
    $ready = $false
    for ($attempt = 0; $attempt -lt 120 -and -not $ready -and -not $app.HasExited; $attempt++) {
        Start-Sleep -Milliseconds 500
        $app.Refresh()
        $db = Get-Item "$work\app\datamancer.db" -ErrorAction SilentlyContinue
        $sidecar = Get-CimInstance Win32_Process -Filter "ParentProcessId=$($app.Id) AND Name='datamancer-backend.exe'"
        $ready = $db.Length -gt 0 -and $sidecar -and $app.MainWindowHandle -ne 0 -and $app.MainWindowTitle -eq 'Datamancer'
    }
    if (-not $ready) { throw 'Installed application did not reach startup readiness.' }
    Write-Output 'Datamancer opened a window and initialized the installed sidecar.'
}
finally {
    # /T also stops the sidecar and the WebView2 processes.
    if (-not $app.HasExited) { taskkill.exe /PID $app.Id /T /F | Out-Null }
}

# A failed check has already thrown. taskkill's exit code (for example when the
# app is already closing) must not fail a successful run.
$global:LASTEXITCODE = 0
