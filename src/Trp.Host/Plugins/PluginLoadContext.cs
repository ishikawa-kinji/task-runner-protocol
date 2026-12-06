using System.Reflection;
using System.Runtime.Loader;
using Trp.Abstractions;

namespace Trp.Host.Plugins;

/// <summary>
/// Isolierter, entladbarer <see cref="AssemblyLoadContext"/> für Task-Plugin-DLLs.
/// Teilt <see cref="ITrpTask"/>-Typen über den Default-Kontext des Hosts.
/// </summary>
internal sealed class PluginLoadContext : AssemblyLoadContext
{
    private static readonly string AbstractionsAssemblyName =
        typeof(ITrpTask).Assembly.GetName().Name
        ?? throw new InvalidOperationException("AssemblyName von Trp.Abstractions konnte nicht ermittelt werden.");

    private readonly string _pluginDirectory;
    private readonly AssemblyDependencyResolver _resolver;

    public PluginLoadContext(string pluginPath) : base(isCollectible: true)
    {
        string fullPath = Path.GetFullPath(pluginPath);
        _pluginDirectory = Path.GetDirectoryName(fullPath)
            ?? throw new ArgumentException($"Ungültiger Plugin-Pfad: {pluginPath}", nameof(pluginPath));
        _resolver = new AssemblyDependencyResolver(fullPath);
    }

    protected override Assembly? Load(AssemblyName assemblyName)
    {
        // Wichtig für Typ-Identität im Single-File-Host: Trp.Abstractions wird immer vom Host geladen.
        if (string.Equals(assemblyName.Name, AbstractionsAssemblyName, StringComparison.OrdinalIgnoreCase))
        {
            return null;
        }

        string? resolvedPath = _resolver.ResolveAssemblyToPath(assemblyName);
        if (resolvedPath is not null)
        {
            return LoadFromAssemblyPath(resolvedPath);
        }

        if (!string.IsNullOrEmpty(assemblyName.Name))
        {
            string localFallback = Path.Combine(_pluginDirectory, assemblyName.Name + ".dll");
            if (File.Exists(localFallback))
            {
                return LoadFromAssemblyPath(localFallback);
            }
        }

        return null;
    }

    protected override nint LoadUnmanagedDll(string unmanagedDllName)
    {
        string? libraryPath = _resolver.ResolveUnmanagedDllToPath(unmanagedDllName);
        return libraryPath is not null ? LoadUnmanagedDllFromPath(libraryPath) : nint.Zero;
    }
}
