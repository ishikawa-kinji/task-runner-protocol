; Task Runner Protocol (TRP) - Inno Setup 7.1+ Installer Script
; Unterstützt User-Installation (HKCU + %LOCALAPPDATA%\Programs) und System-Installation (HKLM + Program Files)

#ifndef AppName
  #define AppName "Task Runner Protocol (C#)"
#endif
#ifndef AppVersion
  #define AppVersion "1.0.0"
#endif
#ifndef HostExePath
  #define HostExePath "..\dist\trp.exe"
#endif
#ifndef TasksDir
  #define TasksDir "..\dist\tasks"
#endif
#ifndef SdkDllPath
  #define SdkDllPath "..\src\Trp.Abstractions\bin\Release\net10.0-windows\Trp.Abstractions.dll"
#endif
#ifndef SamplesDir
  #define SamplesDir "..\samples\Task.Example"
#endif
#ifndef OutputBase
  #define OutputBase "trp-csharp-setup-" + AppVersion
#endif

[Setup]
AppId={{8F5E3B6A-4E2A-4D6D-9B78-4C3B6C8F4B21}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
DefaultDirName={autopf}\TaskRunnerProtocol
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
de.FullInstall=Vollständige Installation (inkl. PlayVideo-Task & Beispiel-Code)
de.MinimalInstall=Nur TRP Host (trp.exe)
de.CustomInstall=Benutzerdefinierte Installation
de.CoreComponent=TRP Host (trp.exe) & trp://-Protokollhandler
de.PlayVideoComponent=PlayVideo Task-Plugin (task.play_video.dll)
de.SamplesComponent=Plugin-SDK (Trp.Abstractions.dll) & Beispiel-Task (C#-Quellcode)
de.AdditionalTasksGroup=Systemintegration:
de.AddToPathTask=Installationsverzeichnis zur PATH-Umgebungsvariable hinzufügen (User oder System je nach Installationsmodus)

en.FullInstall=Full installation (including PlayVideo task & sample source code)
en.MinimalInstall=TRP Host only (trp.exe)
en.CustomInstall=Custom installation
en.CoreComponent=TRP Host (trp.exe) & trp:// protocol handler
en.PlayVideoComponent=PlayVideo task plugin (task.play_video.dll)
en.SamplesComponent=Plugin SDK (Trp.Abstractions.dll) & sample task (C# source code)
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
Source: "{#HostExePath}"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#TasksDir}\task.play_video.dll"; DestDir: "{app}\tasks"; Components: playvideo; Flags: ignoreversion
Source: "{#TasksDir}\task.play_video.deps.json"; DestDir: "{app}\tasks"; Components: playvideo; Flags: ignoreversion skipifsourcedoesntexist
Source: "{#TasksDir}\task.play_video.runtimeconfig.json"; DestDir: "{app}\tasks"; Components: playvideo; Flags: ignoreversion skipifsourcedoesntexist
Source: "{#SdkDllPath}"; DestDir: "{app}\sdk"; Components: samples; Flags: ignoreversion
Source: "{#SamplesDir}\*"; DestDir: "{app}\samples\Task.Example"; Components: samples; Excludes: "bin,bin\*,obj,obj\*"; Flags: ignoreversion recursesubdirs createallsubdirs

[Registry]
; HKA löst automatisch in HKLM (Systemkontext) bzw. HKCU (Userkontext) auf
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: ""; ValueData: "URL:trp Protocol"; Components: core; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""; Components: core
Root: HKA; Subkey: "Software\Classes\trp\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\trp.exe"" ""%1"""; Components: core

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
