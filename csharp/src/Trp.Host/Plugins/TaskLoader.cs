using System.Reflection;
using Trp.Abstractions;
using Trp.Host.Protocol;

namespace Trp.Host.Plugins;

/// <summary>
/// Sucht, lädt und führt dynamische Task-Plugin-DLLs (<c>task.&lt;name&gt;.dll</c>) aus.
/// </summary>
internal static class TaskLoader
{
    public static IReadOnlyList<string> GetSearchDirectories(string baseDirectory)
    {
        string fullBase = Path.GetFullPath(baseDirectory);
        return
        [
            fullBase,
            Path.Combine(fullBase, "tasks")
        ];
    }

    public static string? ResolvePluginPath(string baseDirectory, string taskName)
    {
        if (!TrpUrlParser.IsValidTaskName(taskName))
        {
            return null;
        }

        string fullBase = NormalizeDirectoryPrefix(baseDirectory);
        string dllFileName = $"task.{taskName}.dll";

        string[] candidates =
        [
            Path.Combine(fullBase, dllFileName),
            Path.Combine(fullBase, "tasks", dllFileName),
            Path.Combine(fullBase, "tasks", taskName, dllFileName)
        ];

        foreach (string candidate in candidates)
        {
            string fullCandidate = Path.GetFullPath(candidate);
            if (IsPathInsideDirectory(fullBase, fullCandidate) && File.Exists(fullCandidate))
            {
                return fullCandidate;
            }
        }

        return null;
    }

    public static async Task<TaskResult> ExecuteTaskAsync(
        TrpUrl url,
        string baseDirectory,
        Action<string> log,
        CancellationToken cancellationToken = default)
    {
        string? pluginPath = ResolvePluginPath(baseDirectory, url.TaskName);
        if (pluginPath is null)
        {
            string searched = string.Join(
                Environment.NewLine,
                GetSearchCandidateDisplayPaths(baseDirectory, url.TaskName).Select(p => $"  - {p}"));

            return TaskResult.Fail(
                1,
                $"Task '{url.TaskName}' nicht gefunden. Gesuchte DLL-Pfade:{Environment.NewLine}{searched}");
        }

        var loadContext = new PluginLoadContext(pluginPath);
        try
        {
            Assembly assembly = loadContext.LoadFromAssemblyPath(pluginPath);
            (Type? taskType, string? selectionError) = SelectTaskType(assembly, url.TaskName);
            if (taskType is null)
            {
                return TaskResult.Fail(1, selectionError ?? $"Keine passende ITrpTask-Implementierung in '{pluginPath}' gefunden.");
            }

            if (Activator.CreateInstance(taskType) is not ITrpTask taskInstance)
            {
                return TaskResult.Fail(1, $"Typ '{taskType.FullName}' konnte nicht als ITrpTask instanziiert werden.");
            }

            var context = new TaskContext(
                Protocol: url.Protocol,
                TaskName: url.TaskName,
                RawTaskPath: url.RawTaskPath,
                RawUrl: url.RawUrl,
                Arguments: url.Arguments,
                HostDirectory: Path.GetFullPath(baseDirectory),
                Log: log);

            TaskResult result = await taskInstance.ExecuteAsync(context, cancellationToken).ConfigureAwait(false);
            return result ?? TaskResult.Ok();
        }
        catch (OperationCanceledException)
        {
            return TaskResult.Fail(1, $"Task '{url.TaskName}' wurde abgebrochen.");
        }
        catch (Exception ex)
        {
            return TaskResult.Fail(1, $"Fehler beim Ausführen von Task '{url.TaskName}': {ex.Message}");
        }
        finally
        {
            loadContext.Unload();
        }
    }

    public static IReadOnlyList<TaskDescriptor> DiscoverTasks(string baseDirectory)
    {
        string fullBase = Path.GetFullPath(baseDirectory);
        var discoveredFiles = new List<string>();
        var seenPaths = new HashSet<string>(StringComparer.OrdinalIgnoreCase);

        void AddMatches(string directory)
        {
            if (!Directory.Exists(directory))
            {
                return;
            }

            foreach (string file in Directory.EnumerateFiles(directory, "task.*.dll", SearchOption.TopDirectoryOnly))
            {
                string fullFile = Path.GetFullPath(file);
                if (seenPaths.Add(fullFile))
                {
                    discoveredFiles.Add(fullFile);
                }
            }
        }

        AddMatches(fullBase);

        string tasksDir = Path.Combine(fullBase, "tasks");
        AddMatches(tasksDir);

        if (Directory.Exists(tasksDir))
        {
            foreach (string subDir in Directory.EnumerateDirectories(tasksDir))
            {
                AddMatches(subDir);
            }
        }

        var descriptors = new List<TaskDescriptor>(discoveredFiles.Count);
        foreach (string filePath in discoveredFiles)
        {
            descriptors.Add(InspectPlugin(filePath));
        }

        return descriptors
            .OrderBy(d => d.TaskName, StringComparer.OrdinalIgnoreCase)
            .ThenBy(d => d.PluginPath, StringComparer.OrdinalIgnoreCase)
            .ToArray();
    }

    private static TaskDescriptor InspectPlugin(string pluginPath)
    {
        string fileName = Path.GetFileName(pluginPath);
        string fallbackName = fileName.StartsWith("task.", StringComparison.OrdinalIgnoreCase)
            && fileName.EndsWith(".dll", StringComparison.OrdinalIgnoreCase)
            && fileName.Length > "task..dll".Length
            ? fileName["task.".Length..^".dll".Length]
            : Path.GetFileNameWithoutExtension(fileName);

        var loadContext = new PluginLoadContext(pluginPath);
        try
        {
            Assembly assembly = loadContext.LoadFromAssemblyPath(pluginPath);
            (Type? taskType, string? error) = SelectTaskType(assembly, fallbackName);
            if (taskType is null)
            {
                return new TaskDescriptor(fallbackName, pluginPath, null, null, error);
            }

            TrpTaskAttribute? attr = taskType.GetCustomAttribute<TrpTaskAttribute>();
            string effectiveName = fallbackName;
            if (attr is not null && TrpUrlParser.TryNormalizeTaskName(attr.Name, out string normalized, out _))
            {
                effectiveName = normalized;
            }

            string? description = attr?.Description;
            if (string.IsNullOrWhiteSpace(description) && taskType.GetConstructor(Type.EmptyTypes) is not null)
            {
                if (Activator.CreateInstance(taskType) is ITrpTask instance && !string.IsNullOrWhiteSpace(instance.Description))
                {
                    description = instance.Description;
                }
            }

            return new TaskDescriptor(effectiveName, pluginPath, taskType.FullName, description);
        }
        catch (Exception ex)
        {
            return new TaskDescriptor(fallbackName, pluginPath, null, null, ex.Message);
        }
        finally
        {
            loadContext.Unload();
        }
    }

    private static (Type? TaskType, string? Error) SelectTaskType(Assembly assembly, string targetTaskName)
    {
        Type[] types;
        try
        {
            types = assembly.GetExportedTypes();
        }
        catch (ReflectionTypeLoadException ex)
        {
            types = ex.Types.OfType<Type>().Where(t => t.IsPublic || t.IsNestedPublic).ToArray();
        }

        List<Type> candidates = types
            .Where(t => !t.IsAbstract && !t.IsInterface && typeof(ITrpTask).IsAssignableFrom(t))
            .ToList();

        if (candidates.Count == 0)
        {
            return (null, $"Keine öffentliche ITrpTask-Implementierung in '{Path.GetFileName(assembly.Location)}' gefunden.");
        }

        Type? attributedMatch = candidates.FirstOrDefault(t =>
        {
            TrpTaskAttribute? attr = t.GetCustomAttribute<TrpTaskAttribute>();
            if (attr is null)
            {
                return false;
            }

            if (attr.Name.Equals(targetTaskName, StringComparison.OrdinalIgnoreCase))
            {
                return true;
            }

            return TrpUrlParser.TryNormalizeTaskName(attr.Name, out string normalized, out _)
                && normalized.Equals(targetTaskName, StringComparison.OrdinalIgnoreCase);
        });

        if (attributedMatch is not null)
        {
            return (attributedMatch, null);
        }

        if (candidates.Count == 1)
        {
            return (candidates[0], null);
        }

        string typeNames = string.Join(", ", candidates.Select(c => c.FullName));
        return (null, $"Mehrere ITrpTask-Implementierungen gefunden ({typeNames}), aber keine mit [TrpTask(\"{targetTaskName}\")] markiert.");
    }

    private static string[] GetSearchCandidateDisplayPaths(string baseDirectory, string taskName)
    {
        string fullBase = Path.GetFullPath(baseDirectory);
        string dllFileName = $"task.{taskName}.dll";
        return
        [
            Path.Combine(fullBase, dllFileName),
            Path.Combine(fullBase, "tasks", dllFileName),
            Path.Combine(fullBase, "tasks", taskName, dllFileName)
        ];
    }

    private static string NormalizeDirectoryPrefix(string directory)
    {
        string full = Path.GetFullPath(directory)
            .TrimEnd(Path.DirectorySeparatorChar, Path.AltDirectorySeparatorChar);
        return full + Path.DirectorySeparatorChar;
    }

    private static bool IsPathInsideDirectory(string normalizedDirectoryPrefix, string fullCandidatePath) =>
        fullCandidatePath.StartsWith(normalizedDirectoryPrefix, StringComparison.OrdinalIgnoreCase);
}
