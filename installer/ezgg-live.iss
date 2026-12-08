; EZGG Live installer (Inno Setup 6)
; Build: run scripts/fetch.ps1 and scripts/brand.ps1 first, then:  iscc /DAppVersion=0.1.0 installer\ezgg-live.iss

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif
#define AppName "EZGG Live"
#define BuildDir "..\build"
#include "..\build\version.iss"

[Setup]
; AppId is from when this was called EZ Broadcast. Keep it: it lets old installs upgrade in place
AppId=EZGGco.EZBroadcast
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion} (OBS Studio {#ObsVersion})
AppPublisher=EZGGco
AppPublisherURL=https://ezggco.com
DefaultDirName={localappdata}\Programs\EZGG Live
DefaultGroupName={#AppName}
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\dist
OutputBaseFilename=EZGG-Live-Setup-{#AppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
SetupIconFile=..\branding\ezgg-live.ico
UninstallDisplayIcon={app}\ezgg-live.ico
; Windows' Restart Manager can't close OBS's browser-source processes, so
; PrepareToInstall closes EZGG Live itself.
CloseApplications=no
RestartApplications=no
LicenseFile=..\NOTICE.md
DisableProgramGroupPage=yes

[Types]
Name: "recommended"; Description: "Recommended (EZ picks)"
Name: "full";        Description: "Everything"
Name: "custom";      Description: "Choose plugins"; Flags: iscustom

[Components]
Name: "core"; Description: "EZGG Live core (OBS Studio {#ObsVersion} + EZ look, profile & scenes)"; Types: recommended full custom; Flags: fixed
Name: "ezchat"; Description: "EZ Chat - every chat in one dock, an on-stream chat overlay and alerts"; Types: recommended full
Name: "overlays"; Description: "EZ overlay pack - EZGG stinger transitions (wipe and glass shatter) and animated alerts"; Types: recommended full

#include "..\build\components.iss"

[Files]
; OBS Studio itself
Source: "{#BuildDir}\obs\*"; DestDir: "{app}"; Components: core; Flags: recursesubdirs createallsubdirs ignoreversion
; Portable mode: keeps EZGG Live's settings in {app}\config, separate from any regular OBS install
Source: "..\config\portable_mode.txt"; DestDir: "{app}"; Components: core; Flags: ignoreversion
; Default EZ config — only written on first install so updates never wipe a user's setup
Source: "..\config\obs-studio\*"; DestDir: "{app}\config\obs-studio"; Excludes: "themes\*"; Components: core; Flags: recursesubdirs createallsubdirs onlyifdoesntexist uninsneveruninstall
; Existing installs keep their scenes; the ready-made EZ scenes come in as a second
; scene collection, "EZGG Live Ready" (Scene Collection menu), renamed in [Code]
Source: "..\config\obs-studio\basic\scenes\EZGG_Live.json"; DestDir: "{app}\config\obs-studio\basic\scenes"; DestName: "EZGG_Live_Ready.json"; Components: core; Check: HadScenes; Flags: onlyifdoesntexist uninsneveruninstall
; EZ theme: always updated, so theme fixes reach existing installs
Source: "..\config\obs-studio\themes\*"; DestDir: "{app}\config\obs-studio\themes"; Components: core; Flags: ignoreversion
Source: "..\branding\ezgg-live.ico"; DestDir: "{app}"; Components: core; Flags: ignoreversion
; EZGG Live brand plugin: EZ icon on every window and the tray, EZGG Live in the title bar
Source: "{#BuildDir}\brand\*"; DestDir: "{app}"; Components: core; Flags: recursesubdirs createallsubdirs ignoreversion
; EZ Chat helper (serves the chat dock/overlay on 127.0.0.1 and launches OBS)
Source: "{#BuildDir}\ez-chat\ez-chat.exe"; DestDir: "{app}\ez-chat"; Components: ezchat; Flags: ignoreversion
; EZ overlay pack: the stingers (set up as transitions in [Code]) and one animated alert per
; alert type (EZ Chat's "Use the EZ overlay pack" button copies them in again)
Source: "..\overlays\stinger\*"; DestDir: "{app}\overlays\stinger"; Components: overlays; Flags: ignoreversion
Source: "..\overlays\alerts\*"; DestDir: "{app}\overlays\alerts"; Components: overlays; Flags: ignoreversion
; ...and EZ Chat's alerts start with them, unless the user already has alert images
Source: "..\overlays\alerts\*"; DestDir: "{app}\ez-chat\images"; Components: overlays and ezchat; Check: NoAlertImagesYet; Flags: ignoreversion uninsneveruninstall
; Upgrades from before follow alerts: add the follow animation when the pack's sub one is in use
Source: "..\overlays\alerts\alert-follow.webm"; DestDir: "{app}\ez-chat\images"; Components: overlays and ezchat; Check: AddFollowAlert; Flags: ignoreversion uninsneveruninstall

[Icons]
; With EZ Chat: shortcut starts ez-chat.exe, which starts OBS and quits when OBS closes.
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; IconFilename: "{app}\ezgg-live.ico"; Components: ezchat
Name: "{autodesktop}\{#AppName}";  Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; IconFilename: "{app}\ezgg-live.ico"; Components: ezchat; Tasks: desktopicon
; Without EZ Chat: launch OBS directly (it must start with bin\64bit as its working directory)
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ezgg-live.ico"; Components: not ezchat
Name: "{autodesktop}\{#AppName}";  Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ezgg-live.ico"; Components: not ezchat; Tasks: desktopicon

[INI]
; Use the EZ theme unless the user already picked a theme
Filename: "{app}\config\obs-studio\user.ini"; Section: "Appearance"; Key: "Theme"; String: "com.ezggco.Yami.EZ"; Components: core; Flags: createkeyifdoesntexist
; Register the EZ Chat dock in OBS (only if the user has no custom browser docks yet)
Filename: "{app}\config\obs-studio\user.ini"; Section: "BasicWindow"; Key: "ExtraBrowserDocks"; String: "[{{""title"":""EZ Chat"",""url"":""http://127.0.0.1:17770/"",""uuid"":""cb5777ee-a1a3-44c0-b0fd-fe7c57e236aa""}]"; Components: ezchat; Flags: createkeyifdoesntexist

[Registry]
; Windows' "Optimizations for windowed games" breaks OBS's GPU-drawn browser docks
; (EZ Chat shows white or garbled on some GPUs, e.g. RX 9070 XT). Turn it off for our
; obs64.exe only. Only written if there's no per-app graphics setting for it yet,
; so a user's own GPU choice is never overwritten.
Root: HKCU; Subkey: "Software\Microsoft\DirectX\UserGpuPreferences"; ValueType: string; ValueName: "{app}\bin\64bit\obs64.exe"; ValueData: "SwapEffectUpgradeEnable=0;"; Components: core; Flags: createvalueifdoesntexist uninsdeletevalue

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Shortcuts:"

[Run]
Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; Description: "Launch {#AppName}"; Components: ezchat; Flags: nowait postinstall skipifsilent
Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; Description: "Launch {#AppName}"; Components: not ezchat; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: files; Name: "{app}\ez-chat\ez-chat.log"

[InstallDelete]
; Leftovers from when this was called EZ Broadcast
Type: files; Name: "{autoprograms}\EZ Broadcast.lnk"
Type: files; Name: "{autodesktop}\EZ Broadcast.lnk"
Type: files; Name: "{app}\ez-broadcast.ico"
; Remove plugins from a previous install so unticking a component actually removes it
Type: filesandordirs; Name: "{app}\plugins"
; Same for the overlay pack
Type: filesandordirs; Name: "{app}\overlays"

[Code]
var
  FreshAlertImages: Boolean;
  ScenesExisted: Boolean;

// An earlier install already has an EZGG Live scene collection (which is never overwritten).
function HadScenes: Boolean;
begin
  Result := ScenesExisted;
end;

function ScenesDir: String;
begin
  Result := ExpandConstant('{app}\config\obs-studio\basic\scenes\');
end;

// True when an existing EZGG Live scene collection has nothing in any scene: the empty
// placeholder scenes from before v0.1.4. Those are replaced with the ready-made scenes
// instead of being kept. (OBS saves a "source_uuid" for every item in a scene.)
function ScenesAreEmpty(const F: String): Boolean;
var
  S: AnsiString;
begin
  Result := LoadStringFromFile(F, S) and (Pos('"source_uuid"', S) = 0) and (Pos('"items": [{', S) = 0) and
    (Pos('"items":[{', S) = 0);
end;

// Gives the ready-made copy its own name in OBS's Scene Collection menu.
procedure NameReadyScenes;
var
  F: String;
  S: AnsiString;
  P: Integer;
begin
  F := ScenesDir + 'EZGG_Live_Ready.json';
  if not LoadStringFromFile(F, S) then
    Exit;
  P := Pos('"name": "EZGG Live",', S);
  if P = 0 then
    Exit;
  Delete(S, P, Length('"name": "EZGG Live",'));
  Insert('"name": "EZGG Live Ready",', S, P);
  SaveStringToFile(F, S, False);
end;

// The images folder doesn't exist until EZ Chat (or this installer) puts an alert image in it.
function NoAlertImagesYet: Boolean;
begin
  Result := FreshAlertImages;
end;

// An earlier install uses the EZ alert animations but has no follow alert image yet.
function AddFollowAlert: Boolean;
var
  Dir: String;
  R: TFindRec;
begin
  Dir := ExpandConstant('{app}\ez-chat\images\');
  Result := (not FreshAlertImages) and FileExists(Dir + 'alert-sub.webm');
  if Result and FindFirst(Dir + 'alert-follow.*', R) then
  begin
    Result := False;
    FindClose(R);
  end;
end;

// A path as a JSON string body: forward slashes, and \uXXXX for anything outside
// ASCII so the scene file (UTF-8, read and written here as raw bytes) stays valid.
function JsonPath(const S: String): String;
var
  I: Integer;
  C: Char;
begin
  Result := '';
  for I := 1 to Length(S) do
  begin
    C := S[I];
    if C = '\' then
      Result := Result + '/'
    else if C = '"' then
      Result := Result + '\"'
    else if Ord(C) > 126 then
      Result := Result + '\u' + Format('%.4x', [Ord(C)])
    else
      Result := Result + C;
  end;
end;

// Adds one stinger to the transitions list of the scene collection in S, unless
// it's already there. FileName is the stinger's file name in {app}\overlays\stinger;
// Point is OBS's transition point in milliseconds (when the next scene is cut in).
function AddTransition(var S: AnsiString; const Name, FileName: String; Point: Integer): Boolean;
var
  Entry: AnsiString;
  P: Integer;
begin
  Result := False;
  if Pos(FileName, S) > 0 then
    Exit;
  P := Pos('"transitions": [', S);
  if P = 0 then
    Exit;
  P := P + Length('"transitions": [');
  Entry := '{"name": "' + Name + '", "id": "obs_stinger_transition", "settings": {"path": "' +
    JsonPath(ExpandConstant('{app}\overlays\stinger\') + FileName) +
    '", "tp_type": 0, "transition_point": ' + IntToStr(Point) + ', "audio_fade_style": 0}}';
  if Copy(S, P, 1) <> ']' then
    Entry := Entry + ',';
  Insert(Entry, S, P);
  Result := True;
end;

// Adds the EZ stingers to a scene collection file, and makes EZ Stinger the
// current transition the first time if the user was still on the default Fade.
procedure AddStingers(const F: String);
var
  S: AnsiString;
  Changed: Boolean;
  P: Integer;
begin
  if not LoadStringFromFile(F, S) then
    Exit;
  Changed := AddTransition(S, 'EZ Shatter', 'ez-shatter.webm', 600);
  if AddTransition(S, 'EZ Stinger', 'ez-stinger.webm', 650) then
  begin
    Changed := True;
    P := Pos('"current_transition": "Fade"', S);
    if P > 0 then
    begin
      Delete(S, P, Length('"current_transition": "Fade"'));
      Insert('"current_transition": "EZ Stinger"', S, P);
    end;
  end;
  if Changed then
    SaveStringToFile(F, S, False);
end;

// PowerShell that picks this install's OBS, browser-source and EZ Chat
// processes (not any other OBS on the PC).
function EZGGProcs: String;
var
  Dir: String;
begin
  Dir := ExpandConstant('{app}\');
  StringChangeEx(Dir, '''', '''''', True);
  Result := 'Get-Process obs64,obs-browser-page,ez-chat -ErrorAction SilentlyContinue | ' +
    'Where-Object { $_.Path -and $_.Path.StartsWith(''' + Dir + ''', ''OrdinalIgnoreCase'') }';
end;

function RunPowerShell(const Cmd: String): Integer;
begin
  if not Exec('powershell.exe', '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "' + Cmd + '"',
    '', SW_HIDE, ewWaitUntilTerminated, Result) then
    Result := -1;
end;

function EZGGRunning: Boolean;
begin
  Result := DirExists(ExpandConstant('{app}')) and
    (RunPowerShell('if (' + EZGGProcs + ') { exit 1 } else { exit 0 }') = 1);
end;

// Asks OBS to close normally (so it saves its settings), then stops whatever is left.
procedure CloseEZGG;
begin
  RunPowerShell('$p = ' + EZGGProcs + '; $p | Where-Object { $_.ProcessName -eq ''obs64'' } | ForEach-Object { [void]$_.CloseMainWindow() }; ' +
    '$p | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue; ' + EZGGProcs + ' | Stop-Process -Force -ErrorAction SilentlyContinue');
  Sleep(1000);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if not EZGGRunning then
    exit;
  if SuppressibleMsgBox('EZGG Live is open. Setup will close it to update it.' + #13#10#13#10 +
      'If you''re streaming or recording, stop first, then click OK.', mbConfirmation, MB_OKCANCEL, IDOK) <> IDOK then
  begin
    Result := 'Close EZGG Live, then run Setup again.';
    exit;
  end;
  CloseEZGG;
  if EZGGRunning then
    Result := 'EZGG Live is still open. Close OBS (and end ez-chat.exe in Task Manager if needed), then click Back and Next to try again.';
end;

// Add the EZ Events dock (http://127.0.0.1:17770/tracker) to OBS's custom browser
// docks, once per install: a marker file stops it coming back if the user removes it.
procedure AddEventsDock;
var
  Ini, Marker, Docks, Entry: String;
begin
  Marker := ExpandConstant('{app}\ez-chat\events-dock-added');
  if FileExists(Marker) then
    Exit;
  Ini := ExpandConstant('{app}\config\obs-studio\user.ini');
  Docks := Trim(GetIniString('BasicWindow', 'ExtraBrowserDocks', '', Ini));
  if Pos('17770/tracker', Docks) = 0 then
  begin
    Entry := '{"title":"EZ Events","url":"http://127.0.0.1:17770/tracker","uuid":"2998d244-efbb-4e17-bd44-b7ea5708262c"}';
    if (Docks = '') or (Docks = '[]') then
      Docks := '[' + Entry + ']'
    else if (Copy(Docks, 1, 1) = '[') and (Copy(Docks, Length(Docks), 1) = ']') then
      Docks := Copy(Docks, 1, Length(Docks) - 1) + ',' + Entry + ']'
    else
      Exit; // not a list we understand: leave the user's docks alone
    SetIniString('BasicWindow', 'ExtraBrowserDocks', Docks, Ini);
  end;
  SaveStringToFile(Marker, 'EZ Events dock added by the installer. Delete this file to have it added again.', False);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssInstall then
  begin
    FreshAlertImages := not DirExists(ExpandConstant('{app}\ez-chat\images'));
    ScenesExisted := FileExists(ScenesDir + 'EZGG_Live.json');
    // Empty old scenes: swap in the ready-made ones (the file is then copied as new)
    if ScenesExisted and ScenesAreEmpty(ScenesDir + 'EZGG_Live.json') then
    begin
      DeleteFile(ScenesDir + 'EZGG_Live.json.empty-backup');
      if RenameFile(ScenesDir + 'EZGG_Live.json', ScenesDir + 'EZGG_Live.json.empty-backup') then
        ScenesExisted := False;
    end;
  end;
  if CurStep = ssPostInstall then
  begin
    if ScenesExisted then
      NameReadyScenes;
    if WizardIsComponentSelected('ezchat') then
      AddEventsDock;
    if WizardIsComponentSelected('overlays') then
    begin
      AddStingers(ScenesDir + 'EZGG_Live.json');
      AddStingers(ScenesDir + 'EZGG_Live_Ready.json');
    end;
  end;
end;
