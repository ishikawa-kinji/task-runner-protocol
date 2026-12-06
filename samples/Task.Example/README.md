# Beispiel-Task für Task Runner Protocol (TRP)

Dieses Verzeichnis enthält eine eigenständige C#-Vorlage für ein TRP-Task-Plugin (`task.example.dll`).
Es referenziert `..\..\sdk\Trp.Abstractions.dll` direkt und benötigt kein vollständiges Repository.

## Kompilieren

In diesem Ordner (`samples\Task.Example`) ein Terminal öffnen und bauen:

```powershell
dotnet build -c Release
```

Anschließend die erzeugte DLL in den `tasks`-Ordner neben `trp.exe` kopieren (oder direkt dorthin ausgeben):

```powershell
Copy-Item .\bin\Release\net10.0-windows\task.example.dll ..\..\tasks\
```

Alternativ direkt in den `tasks`-Ordner publizieren:

```powershell
dotnet publish -c Release -o ..\..\tasks
```

## Testen

```powershell
..\..\trp.exe info | Out-Host
..\..\trp.exe "trp://example?name=Steve&verbose=1" | Out-Host
```

## Eigenes Plugin ableiten

1. Projektordner kopieren (z. B. nach `Task.MeinTask`).
2. In der `.csproj`-Datei `<AssemblyName>task.mein_task</AssemblyName>` setzen (Dateiname muss dem URL-Schema `trp://mein-task` bzw. `trp://mein_task` entsprechen).
3. `[TrpTask("mein_task", Description = "...")]` und `ExecuteAsync(...)` in der Klasse anpassen.
4. Kompilieren und `task.mein_task.dll` in `<InstallDir>\tasks\` ablegen.
