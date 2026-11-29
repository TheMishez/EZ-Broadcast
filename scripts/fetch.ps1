<#
.SYNOPSIS
  Downloads OBS Studio (portable zip) and the bundled plugins, then stages them for the installer.

.DESCRIPTION
  Default:  uses plugins.lock.json (exact tags + SHA256). Fails if a download doesn't match the lock.
  -Update:  resolves tags from plugins.json (e.g. 'latest'), downloads, and rewrites plugins.lock.json.

  Output:
    build/obs/              OBS Studio tree (bin/, data/, obs-plugins/)
    build/plugins/<id>/     each plugin as an OBS-root-relative tree (obs-plugins/64bit/*.dll, data/obs-plugins/...)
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

$Headers = @{ 'User-Agent' = 'ez-broadcast-build'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $Headers['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Resolve-Release($repo, $tag, $assetRegex) {
  $url = if ($tag -eq 'latest') { "https://api.github.com/repos/$repo/releases/latest" }
         else { "https://api.github.com/repos/$repo/releases/tags/$tag" }
  $rel = Invoke-RestMethod -Uri $url -Headers $Headers
  $asset = $rel.assets | Where-Object { $_.name -match $assetRegex } | Select-Object -First 1
  if (-not $asset) {
    $names = ($rel.assets | ForEach-Object name) -join ', '
    throw "$repo@$($rel.tag_name): no asset matches /$assetRegex/. Assets: $names"
  }
  [pscustomobject]@{ tag = $rel.tag_name; asset = $asset.name; url = $asset.browser_download_url }
}

function Get-Download($entry, $expectedSha) {
  New-Item -ItemType Directory -Force $Cache | Out-Null
  $file = Join-Path $Cache $entry.asset
  if (-not (Test-Path $file)) {
    Write-Host "  downloading $($entry.asset)"
    Invoke-WebRequest -Uri $entry.url -OutFile $file -Headers @{ 'User-Agent' = 'ez-broadcast-build' }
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

# Plugin zips vary: some have obs-plugins/ at the root, some nest it in a folder.
# Find the folder that contains obs-plugins/64bit and treat it as the OBS root.
function Find-PluginRoot($dir) {
  $hit = Get-ChildItem $dir -Recurse -Directory -Filter '64bit' |
         Where-Object { $_.Parent.Name -eq 'obs-plugins' } | Select-Object -First 1
  if (-not $hit) { return $null }
  return $hit.Parent.Parent.FullName
}

New-Item -ItemType Directory -Force $Build | Out-Null
$newLock = [ordered]@{ obs = $null; plugins = [ordered]@{} }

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
  if (-not $Update -and -not $locked) { throw "Plugin '$($p.id)' is not in plugins.lock.json. Run with -Update." }
  $entry = if ($Update) { Resolve-Release $p.repo $p.tag $p.asset } else { $locked }
  $dl = Get-Download $entry ($(if ($Update) { $null } else { $locked.sha256 }))

  $tmp = Join-Path $Build "tmp/$($p.id)"
  Expand-Clean $dl.file $tmp
  $pluginRoot = Find-PluginRoot $tmp
  if (-not $pluginRoot) { throw "$($p.name): no obs-plugins/64bit folder in $($entry.asset). Pick a different asset regex." }

  $stage = Join-Path $Build "plugins/$($p.id)"
  if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
  New-Item -ItemType Directory -Force $stage | Out-Null
  foreach ($sub in 'obs-plugins', 'data') {
    $src = Join-Path $pluginRoot $sub
    if (Test-Path $src) { Copy-Item $src -Destination $stage -Recurse -Force }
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

if ($Update) {
  $newLock | ConvertTo-Json -Depth 5 | Set-Content $LockPath -Encoding UTF8
  Write-Host "Wrote plugins.lock.json - commit it."
}
Write-Host "Staged OBS $obsVersion + $($Manifest.plugins.Count) plugins in build/"
