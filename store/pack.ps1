# Makes the Microsoft Store package from the built program. The Store signs it, so it is left unsigned here.
param(
  [Parameter(Mandatory)] [string] $Exe,
  [Parameter(Mandatory)] [string] $Out,
  [Parameter(Mandatory)] [string] $Version,
  [Parameter(Mandatory)] [string] $Name,
  [Parameter(Mandatory)] [string] $Publisher,
  [Parameter(Mandatory)] [string] $PublisherName
)
$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^[1-9]\d*\.\d+\.\d+$') { throw "The Store needs a version of 1.0.0 or later, not $Version" }

$tools = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" |
  Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1 -ExpandProperty DirectoryName
if (-not $tools) { throw 'The Windows SDK is not installed' }

$stage = Join-Path ([IO.Path]::GetTempPath()) "store-$([guid]::NewGuid())"
New-Item -ItemType Directory $stage | Out-Null
try {
  Copy-Item $Exe "$stage\High-Charity-Agent-Windows.exe"
  Copy-Item "$PSScriptRoot\Assets" $stage -Recurse
  $manifest = Get-Content "$PSScriptRoot\AppxManifest.xml" -Raw
  $words = @{ Name = $Name; Publisher = $Publisher; PublisherName = $PublisherName; Version = "$Version.0" }
  foreach ($w in $words.Keys) { $manifest = $manifest.Replace("{$w}", [Security.SecurityElement]::Escape($words[$w])) }
  Set-Content "$stage\AppxManifest.xml" $manifest -Encoding utf8

  $config = "$stage.xml"
  & "$tools\makepri.exe" createconfig /cf $config /dq en-GB /o | Out-Null
  if ($LASTEXITCODE) { throw 'makepri createconfig failed' }
  & "$tools\makepri.exe" new /pr $stage /cf $config /mn "$stage\AppxManifest.xml" /of "$stage\resources.pri" /o | Out-Null
  if ($LASTEXITCODE) { throw 'makepri new failed' }
  & "$tools\makeappx.exe" pack /d $stage /p $Out /o
  if ($LASTEXITCODE) { throw 'makeappx failed' }
} finally {
  Remove-Item $stage -Recurse -Force
  Remove-Item "$stage.xml" -Force -ErrorAction Ignore
}
