; EZ Broadcast installer (Inno Setup 6)
; Build: run scripts/fetch.ps1 first, then:  iscc /DAppVersion=0.1.0 installer\ez-broadcast.iss

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif
#define AppName "EZ Broadcast"
#define BuildDir "..\build"
#include "..\build\version.iss"

[Setup]
AppId=EZGGco.EZBroadcast
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion} (OBS Studio {#ObsVersion})
AppPublisher=EZGGco
AppPublisherURL=https://ezggco.com
DefaultDirName={localappdata}\Programs\EZ Broadcast
DefaultGroupName={#AppName}
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\dist
OutputBaseFilename=EZ-Broadcast-Setup-{#AppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
SetupIconFile=..\branding\ez-broadcast.ico
UninstallDisplayIcon={app}\ez-broadcast.ico
LicenseFile=..\NOTICE.md
DisableProgramGroupPage=yes

[Types]
Name: "recommended"; Description: "Recommended (EZ picks)"
Name: "full";        Description: "Everything"
Name: "custom";      Description: "Choose plugins"; Flags: iscustom

[Components]
Name: "core"; Description: "EZ Broadcast core (OBS Studio {#ObsVersion} + EZ profile & scenes)"; Types: recommended full custom; Flags: fixed
Name: "ezchat"; Description: "EZ Chat - Twitch, Kick, YouTube and Rumble chat in one dock + on-stream overlay"; Types: recommended full

#include "..\build\components.iss"

[Files]
; OBS Studio itself
Source: "{#BuildDir}\obs\*"; DestDir: "{app}"; Components: core; Flags: recursesubdirs createallsubdirs ignoreversion
; Portable mode: keeps EZ Broadcast's settings in {app}\config, separate from any regular OBS install
Source: "..\config\portable_mode.txt"; DestDir: "{app}"; Components: core; Flags: ignoreversion
; Default EZ config — only written on first install so updates never wipe a user's setup
Source: "..\config\obs-studio\*"; DestDir: "{app}\config\obs-studio"; Excludes: "themes\*"; Components: core; Flags: recursesubdirs createallsubdirs onlyifdoesntexist uninsneveruninstall
; EZ theme: always updated, so theme fixes reach existing installs
Source: "..\config\obs-studio\themes\*"; DestDir: "{app}\config\obs-studio\themes"; Components: core; Flags: ignoreversion
Source: "..\branding\ez-broadcast.ico"; DestDir: "{app}"; Components: core; Flags: ignoreversion
; EZ Chat helper (serves the chat dock/overlay on 127.0.0.1 and launches OBS)
Source: "{#BuildDir}\ez-chat\ez-chat.exe"; DestDir: "{app}\ez-chat"; Components: ezchat; Flags: ignoreversion

[Icons]
; With EZ Chat: shortcut starts ez-chat.exe, which starts OBS and quits when OBS closes.
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; IconFilename: "{app}\ez-broadcast.ico"; Components: ezchat
Name: "{autodesktop}\{#AppName}";  Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; IconFilename: "{app}\ez-broadcast.ico"; Components: ezchat; Tasks: desktopicon
; Without EZ Chat: launch OBS directly (it must start with bin\64bit as its working directory)
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ez-broadcast.ico"; Components: not ezchat
Name: "{autodesktop}\{#AppName}";  Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ez-broadcast.ico"; Components: not ezchat; Tasks: desktopicon

[INI]
; Use the EZ theme unless the user already picked a theme
Filename: "{app}\config\obs-studio\user.ini"; Section: "Appearance"; Key: "Theme"; String: "com.ezggco.Yami.EZ"; Components: core; Flags: createkeyifdoesntexist
; Register the EZ Chat dock in OBS (only if the user has no custom browser docks yet)
Filename: "{app}\config\obs-studio\user.ini"; Section: "BasicWindow"; Key: "ExtraBrowserDocks"; String: "[{{""title"":""EZ Chat"",""url"":""http://127.0.0.1:17770/"",""uuid"":""cb5777ee-a1a3-44c0-b0fd-fe7c57e236aa""}]"; Components: ezchat; Flags: createkeyifdoesntexist

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Shortcuts:"

[Run]
Filename: "{app}\ez-chat\ez-chat.exe"; Parameters: "--launch-obs"; WorkingDir: "{app}\ez-chat"; Description: "Launch {#AppName}"; Components: ezchat; Flags: nowait postinstall skipifsilent
Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; Description: "Launch {#AppName}"; Components: not ezchat; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: files; Name: "{app}\ez-chat\ez-chat.log"

[InstallDelete]
; Remove plugins from a previous install so unticking a component actually removes it
Type: filesandordirs; Name: "{app}\plugins"
