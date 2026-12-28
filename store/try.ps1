# Installs the package on a throwaway build machine, checks that the agent runs from it, then removes it. Never run it on your own PC.
param([Parameter(Mandatory)] [string] $Package, [Parameter(Mandatory)] [string] $Publisher, [Parameter(Mandatory)] [string] $Version)
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'Only for the build machine: it trusts a test certificate' }

$cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My `
  -TextExtension '2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}'
$signed = Join-Path $env:RUNNER_TEMP 'signed.msix'
Copy-Item $Package $signed
Export-Certificate -Cert $cert -FilePath "$signed.cer" | Out-Null
Import-Certificate -FilePath "$signed.cer" -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
$signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" | Select-Object -Last 1
& $signtool sign /fd SHA256 /sha1 $cert.Thumbprint $signed
if ($LASTEXITCODE) { throw 'signing failed' }

Import-Module Appx -UseWindowsPowerShell -WarningAction Ignore
Add-AppxPackage $signed
$app = Get-AppxPackage | Where-Object Publisher -eq $Publisher
"Installed $($app.PackageFullName)"
Start-Process "shell:AppsFolder\$($app.PackageFamilyName)!Agent"
$state = $null
foreach ($i in 1..30) {
  try { $state = Invoke-RestMethod http://127.0.0.1:8462/state -TimeoutSec 2; break } catch { Start-Sleep 1 }
}
if ($state.agent -ne 'high-charity-agent' -or $state.version -ne $Version -or -not $state.tray) { throw "The agent did not start from the package: $($state | ConvertTo-Json)" }
$running = Get-Process High-Charity-Agent-Windows
if ($running.Path -notlike '*\WindowsApps\*') { throw "Running from $($running.Path), not the package" }

$key = 'hc-' + '0' * 40
$home1 = 'http://127.0.0.1:8462'
Invoke-RestMethod "$home1/pause" -Method Post -Headers @{ Origin = $home1 } | Out-Null
Invoke-RestMethod "$home1/key" -Method Post -Body $key -Headers @{ Origin = $home1 } | Out-Null
$kept = Get-ChildItem "$env:LOCALAPPDATA\Packages\$($app.PackageFamilyName)" -Recurse -Filter settings.json
if (-not $kept) { throw 'The key was not kept inside the package' }
Invoke-RestMethod "$home1/quit" -Method Post -Headers @{ Origin = $home1 } | Out-Null
Start-Sleep 3
if (Get-Process High-Charity-Agent-Windows -ErrorAction Ignore) { throw 'Quit did not stop it' }
Remove-AppxPackage $app.PackageFullName
if (Test-Path $kept.FullName) { throw 'Uninstalling left the key behind' }
'Installed, started, kept a key, quit and uninstalled cleanly'
