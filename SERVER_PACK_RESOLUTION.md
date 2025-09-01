# Server Pack Resolution

Remora automatically resolves client-side modpack manifests to server-compatible configurations, ensuring that your containers are suitable for server deployment.

## The Problem

Minecraft modpacks typically provide client-side manifests that include:
- Client-only mods (JEI, JourneyMap, OptiFine, etc.)
- UI enhancements and visual mods
- Performance mods that don't work on servers

When building server containers, these client-only mods cause issues:
- Server startup failures
- Unnecessary bloat in container images
- Incompatible mod combinations

## The Solution

Remora provides automatic server pack resolution through two methods:

### 1. CurseForge API Resolution (Recommended)

When a CurseForge API key is configured, Remora:
1. Detects client manifests using `isServerPack: false`
2. Fetches the corresponding server pack using `serverPackFileId`
3. Downloads and extracts the official server manifest
4. Uses the server-optimized mod list for container building

### 2. Client-Only Mod Filtering (Fallback)

When API access isn't available, Remora:
1. Identifies known client-only mods by project ID
2. Filters them out of the manifest
3. Creates a server-compatible mod list
4. Saves the filtered manifest for reference

## Configuration

### Setting up CurseForge API Access

1. Get a CurseForge API key from [CurseForge for Studios](https://docs.curseforge.com/#getting-started)

2. Add it to your `config.yaml`:
```yaml
curseforge:
  api_key: "your-api-key-here"
  directory: "/path/to/store/downloaded/packs"  # Optional: where to save downloaded server packs
```

3. Or set the environment variable:
```bash
export REMORA_CURSEFORGE_API_KEY="your-api-key-here"
```

### Enhancing Manifests with CurseForge Metadata

If your manifest doesn't have CurseForge metadata, enhance it:

```bash
# Auto-detect from existing files
remora curseforge enhance --auto

# Or specify manually
remora curseforge enhance 1298402 6888024
```

This adds the necessary metadata to your `manifest.json`:
```json
{
  "name": "My Modpack",
  "version": "1.0.0",
  "modId": 1298402,
  "isServerPack": false,
  "serverPackFileId": 6889449
}
```

## Usage

### Building with Server Pack Resolution

```bash
# Build with automatic server pack resolution
remora build

# The process will show:
# 🔍 Checking if server pack resolution is needed...
# 📡 Fetching server pack (File ID: 6889449) from CurseForge API...
# ✅ Successfully fetched server pack from CurseForge API
# 💾 Server manifest saved to: manifest.server.json
```

### Viewing CurseForge Information

```bash
# Fetch detailed information about a modpack file
remora curseforge fetch 1298402 6888024
```

## File Structure

After running server pack resolution, you'll have:

```
your-modpack/
├── manifest.json           # Original client manifest
├── manifest.server.json    # Resolved server manifest (auto-generated)
├── overrides/             # Modpack overrides
└── config.yaml            # Remora configuration
```

If you've configured a CurseForge directory, downloaded server packs will be stored in:

```
{curseforge.directory}/
└── {modpack-name}/
    └── {version}/
        └── {server-pack-filename}.zip
```

For example:
```
/var/lib/remora/packs/
└── ATM10-To-the-Sky/
    └── 1.0.0/
        └── ATM10-To-the-Sky-Server-1.0.0.zip
```

This allows you to:
- Keep downloaded server packs for future builds
- Build containers from different versions
- Share server packs across multiple projects
- Avoid re-downloading the same server pack

## Resolution Flow

```mermaid
graph TD
    A[Client Manifest] --> B{Has CurseForge Metadata?}
    B -->|Yes| C{API Key Configured?}
    B -->|No| F[Filter Client-Only Mods]
    C -->|Yes| D[Fetch Server Pack from API]
    C -->|No| F
    D --> E[Extract Server Manifest]
    E --> G[Server-Ready Manifest]
    F --> G
    G --> H[Build Container]
```

## Supported Client-Only Mods

The fallback filter removes these known client-only mods:

- **JEI (Just Enough Items)** - Recipe viewer
- **JourneyMap** - Minimap and waypoints
- **Mouse Tweaks** - Inventory management
- **AppleSkin** - Food/hunger information
- **Controlling** - Keybind management
- **Xaero's Minimap/World Map** - Alternative minimap
- **REI (Roughly Enough Items)** - Fabric recipe viewer
- **Light Overlay** - Light level display
- **FPS Reducer** - Performance optimization
- And many more...

## Troubleshooting

### API Key Issues

```bash
# Test your API key
remora curseforge fetch 1298402 6888024

# If you get authentication errors:
# 1. Verify your API key is correct
# 2. Check it's properly set in config.yaml or environment
# 3. Ensure you have API access permissions
```

### Missing Server Pack

If a modpack doesn't have a dedicated server pack:
```
⚠️  No server pack file ID found in manifest
🔄 Using client-only mod filtering...
🔧 Filtered out 15 client-only mods
```

This is normal - Remora will use the fallback filtering method.

### Manual Override

You can manually edit the generated `manifest.server.json` if needed:
1. Build once to generate the server manifest
2. Edit `manifest.server.json` to add/remove specific mods
3. Subsequent builds will use your customized server manifest

## Best Practices

1. **Always use CurseForge API when possible** - It provides the most accurate server pack data
2. **Review generated server manifests** - Check `manifest.server.json` to ensure it meets your needs
3. **Test your containers** - Remora automatically tests built images, but verify server functionality
4. **Keep API keys secure** - Use environment variables in production environments
5. **Update regularly** - Server pack definitions may change with modpack updates

## Examples

### Complete Workflow

```bash
# 1. Initialize Remora configuration
remora init

# 2. Add your CurseForge API key to config.yaml
# curseforge:
#   api_key: "your-key-here"

# 3. Enhance your manifest with CurseForge metadata
remora curseforge enhance --auto

# 4. Build server container (with automatic server pack resolution)
remora build

# 5. Push to registry
remora build --push
```

### Working with Different Modpacks

```bash
# ATM10 To the Sky
remora curseforge enhance 1298402 6888024
remora build

# Another modpack
remora curseforge enhance 123456 789012
remora build
```

This server pack resolution system ensures that your Minecraft server containers are properly configured and free of client-only dependencies, making deployment reliable and efficient.