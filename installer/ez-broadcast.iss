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

#include "..\build\components.iss"

[Files]
; OBS Studio itself
Source: "{#BuildDir}\obs\*"; DestDir: "{app}"; Components: core; Flags: recursesubdirs createallsubdirs ignoreversion
; Portable mode: keeps EZ Broadcast's settings in {app}\config, separate from any regular OBS install
Source: "..\config\portable_mode.txt"; DestDir: "{app}"; Components: core; Flags: ignoreversion
; Default EZ config — only written on first install so updates never wipe a user's setup
Source: "..\config\obs-studio\*"; DestDir: "{app}\config\obs-studio"; Components: core; Flags: recursesubdirs createallsubdirs onlyifdoesntexist uninsneveruninstall
Source: "..\branding\ez-broadcast.ico"; DestDir: "{app}"; Components: core; Flags: ignoreversion

[Icons]
; OBS must start with bin\64bit as its working directory
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ez-broadcast.ico"
Name: "{autodesktop}\{#AppName}";  Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; IconFilename: "{app}\ez-broadcast.ico"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Shortcuts:"

[Run]
Filename: "{app}\bin\64bit\obs64.exe"; WorkingDir: "{app}\bin\64bit"; Description: "Launch {#AppName}"; Flags: nowait postinstall skipifsilent

[InstallDelete]
; Remove plugins from a previous install so unticking a component actually removes it
Type: filesandordirs; Name: "{app}\obs-plugins\64bit\*"
Type: filesandordirs; Name: "{app}\data\obs-plugins"
