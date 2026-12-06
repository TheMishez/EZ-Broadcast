<#
.SYNOPSIS
  Downloads OBS Studio (portable zip) and the bundled plugins, then stages them for the installer.

.DESCRIPTION
  Default:  uses plugins.lock.json (exact tags + SHA256). Fails if a download doesn't match the lock.
  -Update:  resolves tags from plugins.json (e.g. 'latest'), downloads, and rewrites plugins.lock.json.
  A plugin that's in plugins.json but not yet in the lock is resolved and added
  automatically, without bumping anything else.

  Output:
    build/obs/              OBS Studio tree (bin/, core/, data/)
    build/plugins/<id>/     each plugin as an OBS-root-relative tree: plugins/<module>/<module>.dll + plugins/<module>/data/
    build/components.iss    generated Inno Setup [Components] + [Files] include
    build/version.iss       generated version defines
#>
param(
  [switch]$Update
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$Root     = Split-Path -Parent $PSScriptRoot
$Manifest = Get-Content (Join-Path $Root 'plugins.json') -Raw | ConvertFrom-Json
$LockPath = Join-Path $Root 'plugins.lock.json'
$Build    = Join-Path $Root 'build'
$Cache    = Join-Path $Build 'cache'

if (-not $Update -and -not (Test-Path $LockPath)) {
  throw "plugins.lock.json not found. Run: scripts/fetch.ps1 -Update  (then commit the lock file)"
}
$Lock = if (Test-Path $LockPath) { Get-Content $LockPath -Raw | ConvertFrom-Json } else { $null }

$Headers = @{ 'User-Agent' = 'ezgg-live-build'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $Headers['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Resolve-Release($repo, $tag, $assetRegex) {
  $url = if ($tag -eq 'latest') { "https://api.github.com/repos/$repo/releases/latest" }
         else { "https://api.github.com/repos/$repo/releases/tags/$tag" }
  $rel = Invoke-RestMethod -Uri $url -Headers $Headers
  $assets = @($rel.assets | Where-Object { $_.name -match $assetRegex })
  if ($assets.Count -eq 0) {
    $names = ($rel.assets | ForEach-Object name) -join ', '
    throw "$repo@$($rel.tag_name): no asset matches /$assetRegex/. Assets: $names"
  }
  # Return every match; callers try them in order until one has a usable layout
  $assets | ForEach-Object { [pscustomobject]@{ tag = $rel.tag_name; asset = $_.name; url = $_.browser_download_url } }
}

function Get-Download($entry, $expectedSha) {
  New-Item -ItemType Directory -Force $Cache | Out-Null
  $file = Join-Path $Cache $entry.asset
  if (-not (Test-Path $file)) {
    Write-Host "  downloading $($entry.asset)"
    Invoke-WebRequest -Uri $entry.url -OutFile $file -Headers @{ 'User-Agent' = 'ezgg-live-build' }
  }
  $sha = (Get-FileHash $file -Algorithm SHA256).Hash.ToLower()
  if ($expectedSha -and $sha -ne $expectedSha) {
    throw "SHA256 mismatch for $($entry.asset): expected $expectedSha, got $sha"
  }
  return @{ file = $file; sha = $sha }
}

function Expand-Clean($zip, $dest) {
  if (Test-Path $dest) { Remove-Item $dest -Recurse -Force }
  Expand-Archive -Path $zip -DestinationPath $dest -Force
}

# OBS 33+ portable layout (old obs-plugins\64bit is "Legacy" in 33 and stops loading in 34):
#   <root>\plugins\<module>\<module>.dll   +   <root>\plugins\<module>\data\
#
# Plugin zips come in three shapes; all get normalised to the layout above:
#   OBS33:   [folder/]<module>/<module>.dll  and  <module>/data/
#   Module:  [folder/]<module>/bin/64bit/*.dll and <module>/data/   (pre-33 ProgramData style)
#   Legacy:  [folder/]obs-plugins/64bit/*.dll and data/obs-plugins/<module>/
function Copy-Into($src, $dst) {
  New-Item -ItemType Directory -Force $dst | Out-Null
  Copy-Item (Join-Path $src '*') -Destination $dst -Recurse -Force
}

function Stage-Plugin($dir, $stage) {
  if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
  $out = Join-Path $stage 'plugins'

  # OBS33 shape: a DLL sitting in a folder of the same name (not inside bin/64bit)
  $native = @(Get-ChildItem $dir -Recurse -File -Filter '*.dll' |
              Where-Object { $_.BaseName -eq $_.Directory.Name -and $_.Directory.Name -ne '64bit' })
  if ($native.Count -gt 0) {
    foreach ($d in $native) { Copy-Into $d.Directory.FullName (Join-Path $out $d.Directory.Name) }
    return 'obs33'
  }

  # Module shape: <module>/bin/64bit/*.dll
  $mods = @(Get-ChildItem $dir -Recurse -Directory -Filter '64bit' |
            Where-Object { $_.Parent.Name -eq 'bin' -and $_.Parent.Parent.Name -ne 'obs-plugins' -and (Get-ChildItem $_.FullName -Filter '*.dll') })
  if ($mods.Count -gt 0) {
    foreach ($m in $mods) {
      $modDir = $m.Parent.Parent
      # OBS only loads plugins\<name>\<name>.dll, so the folder must be named after the
      # plugin DLL, which isn't always the zip's folder name (Advanced Masks ships
      # advmasks\bin\64bit\obs-advanced-masks.dll).
      $dlls = @(Get-ChildItem $m.FullName -Filter '*.dll')
      $main = $dlls | Where-Object { $_.BaseName -eq $modDir.Name } | Select-Object -First 1
      if (-not $main -and $dlls.Count -eq 1) { $main = $dlls[0] }
      if (-not $main) { $main = $dlls | Where-Object { $_.BaseName -like "*$($modDir.Name)*" } | Select-Object -First 1 }
      if (-not $main) { throw "$($modDir.Name): can't tell which of [$(($dlls | ForEach-Object Name) -join ', ')] is the plugin" }
      $dst = Join-Path $out $main.BaseName
      Copy-Into $m.FullName $dst
      $data = Join-Path $modDir.FullName 'data'
      if (Test-Path $data) { Copy-Into $data (Join-Path $dst 'data') }
    }
    return 'module'
  }

  # Legacy shape: obs-plugins/64bit + data/obs-plugins/<module>
  $legacy = Get-ChildItem $dir -Recurse -Directory -Filter '64bit' |
            Where-Object { $_.Parent.Name -eq 'obs-plugins' } | Select-Object -First 1
  if ($legacy) {
    $root = $legacy.Parent.Parent.FullName
    $dataRoot = Join-Path $root 'data/obs-plugins'
    $dataNames = if (Test-Path $dataRoot) { @(Get-ChildItem $dataRoot -Directory | ForEach-Object Name) } else { @() }
    $dlls = @(Get-ChildItem $legacy.FullName -Filter '*.dll')
    if ($dlls.Count -eq 0) { return $null }
    # The module DLL is the one with a matching data folder; everything else in 64bit rides along with it
    $main = ($dlls | Where-Object { $dataNames -contains $_.BaseName } | Select-Object -First 1)
    if (-not $main) { $main = $dlls[0] }
    $dst = Join-Path $out $main.BaseName
    Copy-Into $legacy.FullName $dst
    $data = Join-Path $dataRoot $main.BaseName
    if (Test-Path $data) { Copy-Into $data (Join-Path $dst 'data') }
    return 'legacy'
  }
  return $null
}

New-Item -ItemType Directory -Force $Build | Out-Null
$newLock = [ordered]@{ obs = $null; plugins = [ordered]@{} }
$lockChanged = $false
# Plugins removed from plugins.json get dropped from the lock too
if ($Lock) {
  $ids = @($Manifest.plugins | ForEach-Object id)
  foreach ($k in $Lock.plugins.PSObject.Properties.Name) {
    if ($ids -notcontains $k) { Write-Host "Removing '$k' from lock (no longer in plugins.json)"; $lockChanged = $true }
  }
}

# ---- OBS ----
Write-Host "OBS Studio"
$o = $Manifest.obs
$entry = if ($Update) { Resolve-Release $o.repo $o.tag $o.asset } else { $Lock.obs }
$dl = Get-Download $entry ($(if ($Update) { $null } else { $Lock.obs.sha256 }))
$obsDir = Join-Path $Build 'obs'
Expand-Clean $dl.file $obsDir
if (-not (Test-Path (Join-Path $obsDir 'bin/64bit/obs64.exe'))) {
  # Some zips nest everything in one top folder; flatten it.
  $inner = Get-ChildItem $obsDir -Directory | Where-Object { Test-Path (Join-Path $_.FullName 'bin/64bit/obs64.exe') } | Select-Object -First 1
  if (-not $inner) { throw "OBS zip layout not recognised (no bin/64bit/obs64.exe)" }
  Get-ChildItem $inner.FullName | Move-Item -Destination $obsDir
  Remove-Item $inner.FullName -Recurse -Force
}
$newLock.obs = [ordered]@{ tag = $entry.tag; asset = $entry.asset; url = $entry.url; sha256 = $dl.sha }

# ---- Plugins ----
$components = New-Object System.Collections.Generic.List[string]
$files      = New-Object System.Collections.Generic.List[string]

foreach ($p in $Manifest.plugins) {
  Write-Host "Plugin: $($p.name)"
  $locked = if ($Lock) { $Lock.plugins.$($p.id) } else { $null }
  $resolve = $Update -or -not $locked   # new plugin: resolve just this one
  if (-not $Update -and -not $locked) { Write-Host "  new plugin, adding to lock"; $lockChanged = $true }
  $candidates = if ($resolve) { @(Resolve-Release $p.repo $p.tag $p.asset) } else { @($locked) }
  $stage = Join-Path $Build "plugins/$($p.id)"
  $entry = $null; $dl = $null
  foreach ($c in $candidates) {
    $d = Get-Download $c ($(if ($resolve) { $null } else { $locked.sha256 }))
    $tmp = Join-Path $Build "tmp/$($p.id)"
    Expand-Clean $d.file $tmp
    $layout = Stage-Plugin $tmp $stage
    if ($layout) { $entry = $c; $dl = $d; Write-Host "  using $($c.asset) ($layout layout)"; break }
    Write-Host "  skipped $($c.asset): no plugin DLLs found"
  }
  if (-not $entry) {
    throw "$($p.name): none of [$(($candidates | ForEach-Object asset) -join ', ')] contain a plugin layout we understand."
  }

  # Default plugins are ticked in "Recommended"; all plugins are ticked in "Everything"
  $types = if ($p.default) { 'full recommended' } else { 'full' }
  $desc  = "$($p.name) - $($p.description)" -replace '"', "'"
  $components.Add("Name: ""plugins\$($p.id)""; Description: ""$desc""; Types: $types")
  $files.Add("Source: ""{#BuildDir}\plugins\$($p.id)\*""; DestDir: ""{app}""; Components: plugins\$($p.id); Flags: recursesubdirs createallsubdirs ignoreversion")

  $newLock.plugins[$p.id] = [ordered]@{ tag = $entry.tag; asset = $entry.asset; url = $entry.url; sha256 = $dl.sha }
}

Remove-Item (Join-Path $Build 'tmp') -Recurse -Force -ErrorAction SilentlyContinue

# ---- Generated Inno Setup includes ----
$inc = @('[Components]') + $components + @('', '[Files]') + $files
Set-Content -Path (Join-Path $Build 'components.iss') -Value $inc -Encoding UTF8

$obsVersion = $newLock.obs.tag
Set-Content -Path (Join-Path $Build 'version.iss') -Encoding UTF8 -Value "#define ObsVersion ""$obsVersion"""

if ($Update -or $lockChanged) {
  $newLock | ConvertTo-Json -Depth 5 | Set-Content $LockPath -Encoding UTF8
  Write-Host "Wrote plugins.lock.json - commit it."
}
Write-Host "Staged OBS $obsVersion + $($Manifest.plugins.Count) plugins in build/"
foreach ($p in $Manifest.plugins) {
  $base = Join-Path $Build "plugins/$($p.id)"
  Get-ChildItem $base -Recurse -File -Filter '*.dll' | ForEach-Object {
    Write-Host ("  [{0}] {1}" -f $p.id, $_.FullName.Substring($base.Length + 1))
  }
  # Every plugin needs plugins\<name>\<name>.dll or OBS silently skips it
  $mods = @(Get-ChildItem (Join-Path $base 'plugins') -Directory)
  $ok = @($mods | Where-Object { Test-Path (Join-Path $_.FullName "$($_.Name).dll") })
  if ($ok.Count -eq 0) { throw "$($p.name): no plugins\<name>\<name>.dll after staging; OBS wouldn't load it" }
}
