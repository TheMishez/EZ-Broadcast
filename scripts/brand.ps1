<#
.SYNOPSIS
  Puts the EZGG Live name and EZ icon on the staged OBS build and on EZ Chat.

.DESCRIPTION
  Run after scripts/fetch.ps1, from a Visual Studio x64 developer shell
  (needs cl, lib, dumpbin, rc, cvtres; signtool from the Windows SDK).

  1. Builds the ezgg-live-brand plugin (window, dialog and tray icons + window title)
     against the exact OBS version in plugins.lock.json:
       - headers from the OBS source at that tag
       - import libs generated from the obs.dll / obs-frontend-api.dll we ship
       - Qt from the same obs-deps release OBS pins for that tag (hash-checked)
  2. Patches build/obs/bin/64bit/obs64.exe: EZ icon (Explorer, taskbar pin, Task Manager;
     scripts/IconPatch.cs) and "EZGG Live" as its description, which is the name
     Task Manager shows.
     OBS's code signature is removed first, since editing the exe would break it anyway.
  3. Writes ez-chat/rsrc_windows_amd64.syso so `go build` gives ez-chat.exe the EZ icon
     and a proper name in Task Manager.

  Output:
    build/brand/plugins/ezgg-live-brand/   plugin DLL + data/icons (staged into {app})
    build/obs/bin/64bit/obs64.exe          patched in place
    ez-chat/rsrc_windows_amd64.syso        (gitignored)
#>
param(
  [string]$AppVersion = '0.0.0'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$AppName  = 'EZGG Live'
$Root     = Split-Path -Parent $PSScriptRoot
$Build    = Join-Path $Root 'build'
$Cache    = Join-Path $Build 'cache'
$ObsBin   = Join-Path $Build 'obs/bin/64bit'
$Icon     = Join-Path $Root 'branding/ezgg-live.ico'
$Lock     = Get-Content (Join-Path $Root 'plugins.lock.json') -Raw | ConvertFrom-Json
$ObsTag   = $Lock.obs.tag

# rcedit (resource editor from the Electron project), pinned
$RceditUrl = 'https://github.com/electron/rcedit/releases/download/v2.0.0/rcedit-x64.exe'
$RceditSha = '3e7801db1a5edbec91b49a24a094aad776cb4515488ea5a4ca2289c400eade2a'

if (-not (Test-Path (Join-Path $ObsBin 'obs64.exe'))) { throw "build/obs not staged. Run scripts/fetch.ps1 first." }
foreach ($tool in 'cl', 'lib', 'dumpbin', 'rc', 'cvtres', 'mt', 'cmake') {
  if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
    throw "'$tool' not found. Run this from a Visual Studio x64 developer PowerShell."
  }
}
New-Item -ItemType Directory -Force $Cache | Out-Null

function Get-Verified($url, $file, $sha) {
  if (-not (Test-Path $file)) {
    Write-Host "  downloading $(Split-Path -Leaf $file)"
    Invoke-WebRequest -Uri $url -OutFile $file -Headers @{ 'User-Agent' = 'ezgg-live-build' }
  }
  $got = (Get-FileHash $file -Algorithm SHA256).Hash.ToLower()
  if ($got -ne $sha.ToLower()) {
    Remove-Item $file -Force
    throw "SHA256 mismatch for $(Split-Path -Leaf $file): expected $sha, got $got"
  }
  return $file
}

# Version "1.2.3" / "0.0.0-dev" -> 1,2,3,0 for Windows version resources
function Get-VersionParts($v) {
  $nums = @(([regex]::Matches($v, '\d+') | Select-Object -First 3 | ForEach-Object { [int]$_.Value }))
  while ($nums.Count -lt 3) { $nums += 0 }
  return $nums + 0
}

# ---------------------------------------------------------------- 1. brand plugin
Write-Host "EZGG Live brand plugin (OBS $ObsTag)"

$src = Join-Path $Cache "obs-src-$ObsTag"
if (-not (Test-Path (Join-Path $src 'libobs/obs-module.h'))) {
  if (Test-Path $src) { Remove-Item $src -Recurse -Force }
  Write-Host "  fetching OBS $ObsTag headers"
  git clone --quiet --depth 1 --branch $ObsTag --filter=blob:none --sparse https://github.com/obsproject/obs-studio.git $src
  if ($LASTEXITCODE) { throw "git clone of obs-studio $ObsTag failed" }
  git -C $src sparse-checkout set libobs frontend/api
  if ($LASTEXITCODE) { throw "sparse checkout failed" }
}

# Qt: the obs-deps build OBS pins for this tag (same Qt the shipped Qt6*.dll come from)
$presets = Get-Content (Join-Path $src 'CMakePresets.json') -Raw | ConvertFrom-Json
$deps = ($presets.configurePresets | Where-Object name -eq 'dependencies').vendor.'obsproject.com/obs-studio'.dependencies
$qt = $deps.qt6
$qtRev = if ($qt.revision -and $qt.revision.'windows-x64') { "-v$($qt.revision.'windows-x64')" } else { '' }
$qtZipName = "windows-deps-qt6-$($qt.version)-x64$qtRev.zip"
$qtZip = Get-Verified "$($qt.baseUrl)/$($qt.version)/$qtZipName" (Join-Path $Cache $qtZipName) $qt.hashes.'windows-x64'
$qtDir = Join-Path $Cache "qt6-$($qt.version)"
if (-not (Test-Path (Join-Path $qtDir 'lib/cmake/Qt6/Qt6Config.cmake'))) {
  Write-Host "  extracting Qt $($qt.version)"
  if (Test-Path $qtDir) { Remove-Item $qtDir -Recurse -Force }
  Expand-Archive $qtZip $qtDir
}

# Import libs for the two C APIs the plugin calls, from the DLLs we actually ship
$libDir = Join-Path $Build 'brand-libs'
New-Item -ItemType Directory -Force $libDir | Out-Null
foreach ($name in 'obs', 'obs-frontend-api') {
  $dll = Join-Path $ObsBin "$name.dll"
  $exports = dumpbin /nologo /exports $dll | ForEach-Object {
    if ($_ -match '^\s+\d+\s+[0-9A-Fa-f]+\s+[0-9A-Fa-f]{8}\s+(\S+)') { $Matches[1] }
  }
  if (@($exports).Count -lt 10) { throw "Couldn't read exports from $dll" }
  $def = Join-Path $libDir "$name.def"
  Set-Content $def -Encoding ascii -Value (@("LIBRARY $name.dll", 'EXPORTS') + ($exports | ForEach-Object { "  $_" }))
  lib /nologo /machine:x64 "/def:$def" "/out:$(Join-Path $libDir "$name.lib")" | Out-Null
  if ($LASTEXITCODE) { throw "lib.exe failed for $name" }
}

$bdir = Join-Path $Build 'brand-build'
cmake -S (Join-Path $Root 'ezgg-live-brand') -B $bdir -G 'NMake Makefiles' -DCMAKE_BUILD_TYPE=Release `
  "-DCMAKE_PREFIX_PATH=$qtDir" "-DOBS_SOURCE_DIR=$src" "-DOBS_LIB_DIR=$libDir"
if ($LASTEXITCODE) { throw "cmake configure failed" }
cmake --build $bdir
if ($LASTEXITCODE) { throw "plugin build failed" }

$stage = Join-Path $Build 'brand/plugins/ezgg-live-brand'
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force $stage | Out-Null
Copy-Item (Join-Path $bdir 'ezgg-live-brand.dll') $stage
Copy-Item (Join-Path $Root 'ezgg-live-brand/data') (Join-Path $stage 'data') -Recurse
Write-Host "  staged build/brand/plugins/ezgg-live-brand"

# ---------------------------------------------------------------- 2. obs64.exe
Write-Host "Patching obs64.exe"
$exe = Join-Path $ObsBin 'obs64.exe'
if ((Get-AuthenticodeSignature $exe).Status -ne 'NotSigned') {
  $signtool = Get-Command signtool -ErrorAction SilentlyContinue
  $signtool = if ($signtool) { $signtool.Source } else {
    Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" | Sort-Object FullName | Select-Object -Last 1 -ExpandProperty FullName
  }
  if (-not $signtool) { throw "signtool.exe not found (Windows SDK)" }
  & $signtool remove /s $exe | Out-Null
  if ($LASTEXITCODE) { throw "signtool remove failed" }
}
$rcedit = Get-Verified $RceditUrl (Join-Path $Cache 'rcedit-x64.exe') $RceditSha
# OBS's manifest (Windows 10 compatibility etc.) must survive: Chromium's GPU drawing
# in browser docks/sources depends on it. Saved here, compared after rcedit.
$manBefore = Join-Path $Build 'obs64.manifest.orig'
$manAfter  = Join-Path $Build 'obs64.manifest.patched'
mt -nologo "-inputresource:$exe;#1" "-out:$manBefore" | Out-Null
if ($LASTEXITCODE) { throw "mt.exe couldn't read obs64.exe's manifest" }
# rcedit only for the name strings: its --set-icon adds a second icon instead of
# replacing OBS's named one (IDI_ICON1), so Explorer kept showing the OBS logo.
& $rcedit $exe `
  --set-version-string FileDescription $AppName `
  --set-version-string ProductName $AppName `
  --set-version-string CompanyName 'EZGGco'
if ($LASTEXITCODE) { throw "rcedit failed on obs64.exe" }
mt -nologo "-inputresource:$exe;#1" "-out:$manAfter" | Out-Null
if ($LASTEXITCODE) { throw "obs64.exe lost its manifest after rcedit" }
if ((Get-FileHash $manBefore).Hash -ne (Get-FileHash $manAfter).Hash) {
  Write-Host (Get-Content $manAfter -Raw)
  throw "obs64.exe's manifest changed after rcedit"
}
Add-Type -Path (Join-Path $PSScriptRoot 'IconPatch.cs')
Write-Host "  icon $([IconPatch]::Replace($exe, $Icon))"
mt -nologo "-inputresource:$exe;#1" "-out:$manAfter" | Out-Null
if ($LASTEXITCODE -or (Get-FileHash $manBefore).Hash -ne (Get-FileHash $manAfter).Hash) {
  throw "obs64.exe's manifest changed after the icon patch"
}
Write-Host "  manifest intact"

# ---------------------------------------------------------------- 3. EZ Chat resources
Write-Host "EZ Chat icon + version info"
$v = Get-VersionParts $AppVersion
$vn = $v -join ','
$vs = $v -join '.'
$rcFile = Join-Path $Build 'ez-chat.rc'
$res = Join-Path $Build 'ez-chat.res'
Set-Content $rcFile -Encoding ascii -Value @"
#include <winver.h>
1 ICON "$($Icon -replace '\\', '/')"
1 VERSIONINFO
 FILEVERSION $vn
 PRODUCTVERSION $vn
 FILEOS VOS_NT_WINDOWS32
 FILETYPE VFT_APP
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904B0"
    BEGIN
      VALUE "CompanyName", "EZGGco"
      VALUE "FileDescription", "EZ Chat ($AppName)"
      VALUE "ProductName", "$AppName"
      VALUE "FileVersion", "$vs"
      VALUE "ProductVersion", "$vs"
      VALUE "OriginalFilename", "ez-chat.exe"
      VALUE "LegalCopyright", "EZGGco"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x409, 1200
  END
END
"@
rc /nologo /fo $res $rcFile
if ($LASTEXITCODE) { throw "rc.exe failed" }
$syso = Join-Path $Root 'ez-chat/rsrc_windows_amd64.syso'
cvtres /nologo /machine:x64 "/out:$syso" $res
if ($LASTEXITCODE) { throw "cvtres.exe failed" }

# cvtres adds absolute marker symbols (@comp.id). Go's linker only skips @feat.00 and
# fails on the rest with "sectnum < 0!", so mark them IMAGE_SYM_DEBUG (-2), which it ignores.
$b = [IO.File]::ReadAllBytes($syso)
$symPtr = [BitConverter]::ToUInt32($b, 8)
$symCount = [BitConverter]::ToUInt32($b, 12)
$i = 0
while ($i -lt $symCount) {
  $o = $symPtr + 18 * $i
  $name = [Text.Encoding]::ASCII.GetString($b, $o, 8).TrimEnd([char]0)
  if ([BitConverter]::ToInt16($b, $o + 12) -eq -1 -and $name -ne '@feat.00') {
    $b[$o + 12] = 0xFE; $b[$o + 13] = 0xFF
  }
  $i += 1 + $b[$o + 17]
}
[IO.File]::WriteAllBytes($syso, $b)

Write-Host "Branding done."
