# Service Registry

The registry describes every repository in the MoonWitness workspace. `services.json` is generated from the root `workspace.json` manifest.

## Service kinds

- `http`: HTTP service with a port and health endpoint.
- `mobile`: Mobile application.
- `docs`: Documentation site.
- `dx`: Developer-experience tooling.
- `template`: Service or compose templates.
- `desktop`: Desktop application.
- `cli`: Command-line tool.
- `schema`: Contract or schema repository.
- `orchestrator`: Fleet or deployment orchestrator.
- `tool`: Other developer tooling.

Non-HTTP services use `port: null` and `healthEndpoint: null`. Their registry entry may include a `probeCommand` for verification.

## Validation

Validate JSON syntax with:

```powershell
node -e "const fs=require('fs');JSON.parse(fs.readFileSync('registry/services.json','utf8'));JSON.parse(fs.readFileSync('registry/services.schema.json','utf8'))"
```
