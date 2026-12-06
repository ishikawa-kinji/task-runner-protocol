; Task Runner Protocol (TRP - Go Edition) - Inno Setup 7.1+ Installer Script
; Unterstützt User-Installation (HKCU + %LOCALAPPDATA%\Programs) und System-Installation (HKLM + Program Files)

#ifndef AppName
  #define AppName "Task Runner Protocol (Go)"
#endif
#ifndef AppVersion
  #define AppVersion "1.0.0"
#endif
#ifndef DistDir
  #define DistDir "..\dist"
#endif
#ifndef GoRootDir
  #define GoRootDir ".."
#endif
#ifndef OutputBase
  #define OutputBase "trp-go-setup-" + AppVersion
#endif

[Setup]
AppId={{C4E2B891-9A53-4D27-8E61-7F3A1C9D5E42}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
DefaultDirName={autopf}\TaskRunnerProtocol-Go
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog commandline
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
WizardStyle=modern dynamic
Compression=lzma2
SolidCompression=yes
ChangesEnvironment=yes
ChangesAssociations=yes
UninstallDisplayIcon={app}\trp.exe
OutputDir=..\dist\installer
OutputBaseFilename={#OutputBase}

[Languages]
Name: "de"; MessagesFile: "compiler:Languages\German.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
de.FullInstall=Vollständige Installation (inkl. PlayVideo-Task & Go-SDK-Beispiel)
de.MinimalInstall=Nur TRP Host (trp.exe + trpw.exe)
de.CustomInstall=Benutzerdefinierte Installation
de.CoreComponent=TRP Go Host (trp.exe + trpw.exe) & trp://-Protokollhandler
de.PlayVideoComponent=PlayVideo Task-Plugin (tasks\task.play_video.exe)
de.SamplesComponent=Beispiel-Task (task.example.exe) & Go-SDK-Quellcode (pkg\trpsdk)
de.AdditionalTasksGroup=Systemintegration:
de.AddToPathTask=Installationsverzeichnis zur PATH-Umgebungsvariable hinzufügen (User oder System je nach Installationsmodus)

en.FullInstall=Full installation (including PlayVideo task & Go SDK sample)
en.MinimalInstall=TRP Host only (trp.exe + trpw.exe)
en.CustomInstall=Custom installation
en.CoreComponent=TRP Go Host (trp.exe + trpw.exe) & trp:// protocol handler
en.PlayVideoComponent=PlayVideo task plugin (tasks\task.play_video.exe)
en.SamplesComponent=Sample task (task.example.exe) & Go SDK source code (pkg\trpsdk)
en.AdditionalTasksGroup=System integration:
en.AddToPathTask=Add installation directory to PATH environment variable (user or system depending on install mode)

[Types]
Name: "full"; Description: "{cm:FullInstall}"
Name: "minimal"; Description: "{cm:MinimalInstall}"
Name: "custom"; Description: "{cm:CustomInstall}"; Flags: iscustom

[Components]
Name: "core"; Description: "{cm:CoreComponent}"; Types: full minimal custom; Flags: fixed
Name: "playvideo"; Description: "{cm:PlayVideoComponent}"; Types: full
Name: "samples"; Description: "{cm:SamplesComponent}"; Types: full

[Tasks]
Name: "addtopath"; Description: "{cm:AddToPathTask}"; GroupDescription: "{cm:AdditionalTasksGroup}"

[Files]
Source: "{#DistDir}\trp.exe"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#DistDir}\trpw.exe"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#DistDir}\tasks\task.play_video.exe"; DestDir: "{app}\tasks"; Components: playvideo; Flags: ignoreversion
Source: "{#DistDir}\tasks\task.example.exe"; DestDir: "{app}\tasks"; Components: samples; Flags: ignoreversion
Source: "{#GoRootDir}\go.mod"; DestDir: "{app}\samples"; Components: samples; Flags: ignoreversion
Source: "{#GoRootDir}\README.md"; DestDir: "{app}\samples"; Components: samples; Flags: ignoreversion skipifsourcedoesntexist
Source: "{#GoRootDir}\pkg\trpsdk\sdk.go"; DestDir: "{app}\samples\pkg\trpsdk"; Components: samples; Flags: ignoreversion
Source: "{#GoRootDir}\cmd\task_example\main.go"; DestDir: "{app}\samples\cmd\task_example"; Components: samples; Flags: ignoreversion
Source: "{#GoRootDir}\examples\plugin-csharp\*"; DestDir: "{app}\samples\plugin-csharp"; Components: samples; Excludes: "bin,bin\*,obj,obj\*"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#GoRootDir}\examples\plugin-manifest\*"; DestDir: "{app}\samples\plugin-manifest"; Components: samples; Flags: ignoreversion recursesubdirs createallsubdirs

[Registry]
; HKA löst automatisch in HKLM (Systemkontext) bzw. HKCU (Userkontext) auf
; Für Browser-Aufrufe wird trpw.exe (Windows-GUI-Subsystem) registriert, damit kein Terminal aufblitzt
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: ""; ValueData: "URL:trp Protocol"; Components: core; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""; Components: core
Root: HKA; Subkey: "Software\Classes\trp\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\trpw.exe"" ""%1"""; Components: core

[Code]
procedure GetEnvRegistryLocation(var RootKey: Integer; var SubKeyName: string);
begin
  if IsAdminInstallMode then
  begin
    RootKey := HKEY_LOCAL_MACHINE;
    SubKeyName := 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';
  end
  else
  begin
    RootKey := HKEY_CURRENT_USER;
    SubKeyName := 'Environment';
  end;
end;

function NormalizePathEntry(const Value: string): string;
begin
  Result := RemoveBackslashUnlessRoot(Trim(Value));
end;

procedure AddDirToPath(const DirToAdd: string);
var
  RootKey: Integer;
  SubKeyName: string;
  CurrentPath: string;
  NormalizedTarget: string;
  Remaining: string;
  Entry: string;
  SepPos: Integer;
begin
  GetEnvRegistryLocation(RootKey, SubKeyName);
  NormalizedTarget := NormalizePathEntry(DirToAdd);
  if NormalizedTarget = '' then
    Exit;

  if not RegQueryStringValue(RootKey, SubKeyName, 'Path', CurrentPath) then
    CurrentPath := '';

  Remaining := CurrentPath;
  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;

    if CompareText(NormalizePathEntry(Entry), NormalizedTarget) = 0 then
      Exit;
  end;

  while (Length(CurrentPath) > 0) and (CurrentPath[Length(CurrentPath)] = ';') do
    Delete(CurrentPath, Length(CurrentPath), 1);

  if CurrentPath <> '' then
    CurrentPath := CurrentPath + ';' + NormalizedTarget
  else
    CurrentPath := NormalizedTarget;

  if not RegWriteExpandStringValue(RootKey, SubKeyName, 'Path', CurrentPath) then
    Log('Warnung: PATH-Umgebungsvariable konnte nicht aktualisiert werden.');
end;

procedure RemoveDirFromPath(const DirToRemove: string);
var
  RootKey: Integer;
  SubKeyName: string;
  CurrentPath: string;
  NormalizedTarget: string;
  Remaining: string;
  Entry: string;
  NewPath: string;
  SepPos: Integer;
  Changed: Boolean;
begin
  GetEnvRegistryLocation(RootKey, SubKeyName);
  if not RegQueryStringValue(RootKey, SubKeyName, 'Path', CurrentPath) then
    Exit;

  NormalizedTarget := NormalizePathEntry(DirToRemove);
  if NormalizedTarget = '' then
    Exit;

  Remaining := CurrentPath;
  NewPath := '';
  Changed := False;

  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;

    Entry := Trim(Entry);
    if Entry = '' then
      Continue;

    if CompareText(NormalizePathEntry(Entry), NormalizedTarget) = 0 then
    begin
      Changed := True;
      Continue;
    end;

    if NewPath <> '' then
      NewPath := NewPath + ';' + Entry
    else
      NewPath := Entry;
  end;

  if Changed then
  begin
    if not RegWriteExpandStringValue(RootKey, SubKeyName, 'Path', NewPath) then
      Log('Warnung: PATH-Eintrag konnte beim Deinstallieren nicht entfernt werden.');
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and WizardIsTaskSelected('addtopath') then
    AddDirToPath(ExpandConstant('{app}'));
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RemoveDirFromPath(ExpandConstant('{app}'));
end;
