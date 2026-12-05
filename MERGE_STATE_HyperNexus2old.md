
## Remaining: pnpm lockfile regeneration (needs network)

`pnpm install --frozen-lockfile` fails with:
    specifiers in the lockfile don't match specifiers in package.json:
    * 2 dependencies were added: @hypernexus/adk@workspace:*, @hypernexus/ai@workspace:*
    * 2 dependencies were removed: @tormentnexus/adk@workspace:*, @tormentnexus/ai@workspace:*

Cause: the @tormentnexus -> @hypernexus rename updated `package.json` workspace
specs (correctly - all 12 packages/ dirs are named `@hypernexus/*`), but
`pnpm-lock.yaml` was not regenerated. The sandbox had no network
(os error 10060), so this could not be completed here.

Fix (one command, needs network):
    pnpm install --ignore-scripts     # regenerates pnpm-lock.yaml
    git add pnpm-lock.yaml && git commit

This is the last blocker before `pnpm typecheck` / `pnpm build` can run on the
merged tree. The Go side is fully verified; the TypeScript side still needs
that install to typecheck.
