#pragma explicittypes

; Build with Inno Setup 6 (64-bit). Stage per-architecture binaries in SourceDir:
;   amd64: ISCC.exe /DAppVersion=1.2.1 /DMyArch=amd64 /DSourceDir="C:\release\windows_amd64" deploy\inno\agyhost.iss
;   arm64: ISCC.exe /DAppVersion=1.2.1 /DMyArch=arm64 /DSourceDir="C:\release\windows_arm64" deploy\inno\agyhost.iss
; Never mix architectures in one SourceDir — each arch is compiled separately.
#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\dist"
#endif
#ifndef MyArch
  #define MyArch "amd64"
#endif

[Setup]
AppId={{D6A8B80A-2D51-4E24-9E5B-0C2D9E8F4A11}
AppName=A-L-L-A-H AGY Host
AppVersion={#AppVersion}
AppPublisher=A-L-L-A-H
AppPublisherURL=https://github.com/A-L-L-A-H/mw-agyhost
AppSupportURL=https://github.com/A-L-L-A-H/mw-agyhost/issues
DefaultDirName={localappdata}\Programs\A-L-L-A-H\AGY Host
DefaultGroupName=A-L-L-A-H AGY Host
PrivilegesRequired=lowest
#if MyArch == "arm64"
  ArchitecturesAllowed=arm64
  ArchitecturesInstallIn64BitMode=arm64
#else
  ArchitecturesAllowed=x64
  ArchitecturesInstallIn64BitMode=x64
#endif
DisableProgramGroupPage=yes
CloseApplications=yes
CloseApplicationsFilter=agy-host.exe,agy-hostd.exe,agy-hostctl.exe
RestartApplications=no
UninstallDisplayIcon={app}\agy-host.exe
OutputDir=..\..\dist
OutputBaseFilename=mw-agyhost-setup-{#AppVersion}-windows-{#MyArch}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
InfoAfterFile={#SourceDir}\checksums.txt

; Signing is opt-in: pass /Srelease="<sign command>" to ISCC to enable it.
; Without it the installer is built unsigned (CI default), which keeps the
; compile gate green on runners without a code-signing certificate.
#ifdef SignTool
  SignTool={#SignTool}
  SignedUninstaller=yes
#endif

[Files]
Source: "{#SourceDir}\agy-host.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\agy-hostd.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\agy-hostctl.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\checksums.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\A-L-L-A-H AGY Host"; Filename: "{app}\agy-host.exe"; WorkingDir: "{app}"
Name: "{userdesktop}\A-L-L-A-H AGY Host"; Filename: "{app}\agy-host.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional shortcuts:"; Flags: unchecked
Name: "addtopath"; Description: "Add agy-hostctl to my PATH (current user)"; GroupDescription: "Command-line tools:"; Flags: unchecked

[Registry]
; Append {app} to the per-user PATH only when the opt-in task is selected.
; No elevation, no machine-wide writes. Inno Setup's uninsdeletevalue is NOT
; used: this entry must be removed by the precise uninstall code below.
Root: HKCU; Subkey: "Environment"; ValueType: string; ValueName: "Path"; ValueData: "{olddata};{app}"; Tasks: addtopath; Check: NeedsAddPath(ExpandConstant('{app}'))

[Run]
Filename: "{app}\agy-host.exe"; Description: "Launch A-L-L-A-H AGY Host tray"; WorkingDir: "{app}"; Flags: nowait postinstall skipifsilent

[Code]
function NeedsAddPath(Param: string): Boolean;
var
  OrigPath: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then begin
    Result := True;
    exit;
  end;
  Result := Pos(';' + Param + ';', ';' + OrigPath + ';') = 0;
end;

function RemoveSegmentFromPath(PathValue, Segment: string): string;
var
  Parts: TStringList;
  I: Integer;
  Rebuilt: string;
begin
  Parts := TStringList.Create;
  try
    Parts.StrictDelimiter := True;
    Parts.Delimiter := ';';
    Parts.DelimitedText := PathValue;
    Rebuilt := '';
    for I := 0 to Parts.Count - 1 do begin
      if Parts[I] = Segment then Continue;
      if Rebuilt <> '' then Rebuilt := Rebuilt + ';';
      Rebuilt := Rebuilt + Parts[I];
    end;
    Result := Rebuilt;
  finally
    Parts.Free;
  end;
end;

procedure RemovePathFromHKCU(Param: string);
var
  OrigPath, NewPath: string;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then exit;
  NewPath := RemoveSegmentFromPath(OrigPath, Param);
  if NewPath <> OrigPath then begin
    RegWriteStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', NewPath);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then begin
    RemovePathFromHKCU(ExpandConstant('{app}'));
  end;
end;
