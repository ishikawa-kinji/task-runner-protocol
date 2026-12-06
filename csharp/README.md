# Task Runner Protocol (TRP) — C#-Implementierung (.NET 10)

Die produktive .NET-10-Implementierung von TRP auf Basis von dynamisch nachladbaren Plugin-DLLs (`task.<name>.dll`) über `AssemblyLoadContext`.

## Architektur

```text
dist/
├── trp.exe                            # Single-File-WinExe-Host (AttachConsole / MessageBoxW)
├── framework-dependent/trp.exe        # Output von SingleFile-FrameworkDependent (~223 KB)
├── installer/trp-csharp-setup-1.0.0.exe
└── tasks/
    └── task.play_video.dll            # Isoliertes Plugin (AssemblyLoadContext)
```

- **Host-Vertrag (`src/Trp.Abstractions`):** Definiert `ITrpTask`, `[TrpTask]`, `TaskContext` und `TaskResult`.
- **Single-File-Host (`src/Trp.Host`):** URL-Parser (`trp://`), HKCU/HKCR-Registry-Verwaltung, collectible `PluginLoadContext` und Win32-UI (`NativeUi`).
- **Beispiel-Projekt (`samples/Task.Example`):** Eigenständige C#-Vorlage gegen `sdk/Trp.Abstractions.dll`, die auch vom Installer mitausgeliefert wird.

## Bauen, Testen & Installer erstellen

```powershell
# Komplett bauen + 18 Tests + Inno-Setup-Installer
.\build.ps1 -RunTests -BuildInstaller

# Self-Contained Single-File (benötigt beim ersten Mal NuGet-Zugang für .NET-10-Runtime)
.\build.ps1 -Mode SelfContained -BuildInstaller

# Nur Installer neu bauen
.\installer\build-installer.ps1 -Mode FrameworkDependent
```

## Eigenes Plugin schreiben

1. Klassenbibliothek auf `net10.0-windows` mit `<AssemblyName>task.mein_task</AssemblyName>` und `<EnableDynamicLoading>true</EnableDynamicLoading>` anlegen.
2. `Trp.Abstractions.dll` mit `<Private>false</Private>` referenzieren (siehe [samples/Task.Example](samples/Task.Example/README.md)).
3. `ITrpTask` implementieren und per `dotnet publish -c Release` in `tasks\` ablegen.
