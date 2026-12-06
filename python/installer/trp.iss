; Task Runner Protocol (TRP - Python Edition) - Inno Setup 7.1+ Installer Script
; Unterstützt User-Installation (HKCU + %LOCALAPPDATA%\Programs) und System-Installation (HKLM + Program Files)

#ifndef AppName
  #define AppName "Task Runner Protocol (Python)"
#endif
#ifndef AppVersion
  #define AppVersion "1.0.0"
#endif
#ifndef DistDir
  #define DistDir "..\dist"
#endif
#ifndef EmbeddedRuntimeDir
  #define EmbeddedRuntimeDir ""
#endif
#ifndef ReadmePath
  #define ReadmePath "..\README.md"
#endif
#ifndef OutputBase
  #define OutputBase "trp-python-setup-" + AppVersion
#endif

[Setup]
AppId={{3A7C9D12-6F14-4B8E-9C35-2D1E4F8A7B10}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
DefaultDirName={autopf}\TaskRunnerProtocol-Python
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
OutputDir=..\dist\installer
OutputBaseFilename={#OutputBase}

[Languages]
Name: "de"; MessagesFile: "compiler:Languages\German.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
de.FullInstall=Vollständige Installation (inkl. PlayVideo-Task & Beispiel-Plugin)
de.MinimalInstall=Nur TRP Host (trp.pyzw + Launcher)
de.CustomInstall=Benutzerdefinierte Installation
de.CoreComponent=TRP Python Host (trp.pyzw, trp.ps1, trp.cmd) & trp://-Protokollhandler
de.PlayVideoComponent=PlayVideo Task-Plugin (tasks\task.play_video.py)
de.SamplesComponent=Beispiel-Plugin (tasks\task.example.py) & Dokumentation
de.AdditionalTasksGroup=Systemintegration:
de.AddToPathTask=Installationsverzeichnis zur PATH-Umgebungsvariable hinzufügen (User oder System je nach Installationsmodus)

en.FullInstall=Full installation (including PlayVideo task & sample plugin)
en.MinimalInstall=TRP Host only (trp.pyzw + launchers)
en.CustomInstall=Custom installation
en.CoreComponent=TRP Python Host (trp.pyzw, trp.ps1, trp.cmd) & trp:// protocol handler
en.PlayVideoComponent=PlayVideo task plugin (tasks\task.play_video.py)
en.SamplesComponent=Sample plugin (tasks\task.example.py) & documentation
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
Source: "{#DistDir}\trp.pyzw"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#DistDir}\trp.ps1"; DestDir: "{app}"; Components: core; Flags: ignoreversion
Source: "{#DistDir}\trp.cmd"; DestDir: "{app}"; Components: core; Flags: ignoreversion
#if EmbeddedRuntimeDir != ""
Source: "{#EmbeddedRuntimeDir}\*"; DestDir: "{app}\runtime"; Components: core; Excludes: "__pycache__,__pycache__\*"; Flags: ignoreversion recursesubdirs createallsubdirs
#endif
Source: "{#DistDir}\tasks\task.play_video.py"; DestDir: "{app}\tasks"; Components: playvideo; Flags: ignoreversion
Source: "{#DistDir}\tasks\task.example.py"; DestDir: "{app}\tasks"; Components: samples; Flags: ignoreversion
Source: "{#ReadmePath}"; DestDir: "{app}"; Components: samples; Flags: ignoreversion skipifsourcedoesntexist

[Registry]
; HKA löst automatisch in HKLM (Systemkontext) bzw. HKCU (Userkontext) auf
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: ""; ValueData: "URL:trp Protocol"; Components: core; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\trp"; ValueType: string; ValueName: "URL Protocol"; ValueData: ""; Components: core
#if EmbeddedRuntimeDir != ""
Root: HKA; Subkey: "Software\Classes\trp\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\runtime\pythonw.exe"" ""{app}\trp.pyzw"" ""%1"""; Components: core
#else
Root: HKA; Subkey: "Software\Classes\trp\shell\open\command"; ValueType: string; ValueName: ""; ValueData: "{code:GetPythonProtocolCommand}"; Components: core
#endif

[Code]
function FindSystemPythonwExecutable(): string;
var
  PathEnv: string;
  Remaining: string;
  Entry: string;
  Candidate: string;
  SepPos: Integer;
begin
  Result := '';
  PathEnv := GetEnv('PATH');
  Remaining := PathEnv;

  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Trim(Copy(Remaining, 1, SepPos - 1));
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Trim(Remaining);
      Remaining := '';
    end;

    if (Entry <> '') and (Pos('\windowsapps', LowerCase(Entry)) = 0) then
    begin
      Candidate := AddBackslash(Entry) + 'pythonw.exe';
      if FileExists(Candidate) then
      begin
        Result := Candidate;
        Exit;
      end;
    end;
  end;
end;

function GetPythonProtocolCommand(Param: string): string;
var
  PythonwPath: string;
  PywUserPath: string;
  PywWinPath: string;
  AppPyzw: string;
begin
  AppPyzw := ExpandConstant('{app}\trp.pyzw');
  PythonwPath := FindSystemPythonwExecutable();
  if PythonwPath <> '' then
  begin
    Result := '"' + PythonwPath + '" "' + AppPyzw + '" "%1"';
    Exit;
  end;

  PywUserPath := ExpandConstant('{localappdata}\Programs\Python\Launcher\pyw.exe');
  if FileExists(PywUserPath) then
  begin
    Result := '"' + PywUserPath + '" -3 "' + AppPyzw + '" "%1"';
    Exit;
  end;

  PywWinPath := ExpandConstant('{win}\pyw.exe');
  if FileExists(PywWinPath) then
  begin
    Result := '"' + PywWinPath + '" -3 "' + AppPyzw + '" "%1"';
    Exit;
  end;

  Result := 'pyw.exe -3 "' + AppPyzw + '" "%1"';
end;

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
