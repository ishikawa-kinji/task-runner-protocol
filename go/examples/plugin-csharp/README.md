# Sprachoffenes Plugin-Beispiel in C# für den Go-TRP-Host

Dieses Beispiel zeigt, warum die Subprocess-Architektur des Go-Hosts komplett **sprachoffen** ist: Der Go-Host (`trp.exe` / `trpw.exe`) ruft hier ein eigenständiges C#-/.NET-10-Binary (`task.csharp_demo.exe`) auf – **ohne** `pkg/trpsdk`, **ohne** CGO und **ohne** gemeinsame Laufzeitbibliotheken.

## Das 4-Schritte-Protokoll am Beispiel ([Program.cs](Program.cs))

1. **Discovery (`--trp-describe`):** Beim Aufruf von `trp.exe info` startet der Go-Host das Plugin mit `--trp-describe` und erwartet auf `stdout` ein JSON-Objekt:
   ```json
   {"name":"csharp_demo","description":"Sprachoffenes C#-Plugin (.NET 10) für den Go-Host ..."}
   ```
2. **Request einlesen (`stdin`):** Bei `trp://csharp_demo?name=Steve&verbose&tag=csharp&tag=go-host` übergibt der Go-Host den Kontext als JSON auf `stdin`:
   ```json
   {
     "protocol": "trp",
     "taskName": "csharp_demo",
     "rawTaskPath": "csharp_demo",
     "rawUrl": "trp://csharp_demo?name=Steve&verbose&tag=csharp&tag=go-host",
     "hostDirectory": "D:\\Projects\\task-runner-protocol\\go\\dist",
     "values": {
       "name": ["Steve"],
       "verbose": [""],
       "tag": ["csharp", "go-host"]
     }
   }
   ```
3. **Live-Logs (`stderr`):** Alles, was das Plugin nach `stderr` schreibt, reicht der Go-Host direkt an das Terminal durch (ohne das Ergebnis-JSON auf `stdout` zu verunreinigen).
4. **Ergebnis (`stdout` + Exit-Code):** Das Plugin antwortet auf `stdout` (UTF-8 **ohne BOM**) mit:
   ```json
   {"status":0,"message":"Hallo Steve aus C# (.NET 10.0.15), gestartet vom Go-Host!"}
   ```
   Bei Fehlern liefert es einen Exit-Code ungleich `0` (testbar mit `?fail`).

## Bauen & direkt mit dem Go-Host testen

```powershell
# Direkt über das Go-Buildskript mitbauen:
cd ..\..
.\build.ps1 -IncludeCSharpExample

# Oder manuell publishen:
dotnet publish .\examples\plugin-csharp\Task.CSharpDemo.csproj -c Release -r win-x64 --self-contained false -p:PublishSingleFile=true -p:DebugType=none -p:DebugSymbols=false -p:AllowedReferenceRelatedFileExtensions=none -o .\dist\tasks

# Mit dem Go-Host testen:
.\dist\trp.exe info
.\dist\trp.exe "trp://csharp_demo?name=Steve&verbose&tag=csharp&tag=go-host"
.\dist\trp.exe "trp://csharp_demo?fail"
```
