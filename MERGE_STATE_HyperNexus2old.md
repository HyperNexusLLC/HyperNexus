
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

## TypeScript typecheck: 58 errors, NOT yet clean

`pnpm install` succeeded (lockfile was fine - the earlier mismatch was a stale
state). `pnpm exec tsc --noEmit -p apps/web/tsconfig.json` reports 58 errors:

    42 TS2300  duplicate identifier   <- from my import-union script
     8 TS2307  cannot find module
     3 TS2304 / 2 TS2353 / 1 TS2552 / 1 TS2339 / 1 TS2305

Fixed so far: healer/view.tsx - my union script spliced `import { trpc }` INTO
the middle of a multi-line lucide-react import, breaking parsing. Restored the
import block order.

NOT fixed (needs care): the 42 duplicate identifiers in
  - apps/web/src/app/dashboard/mcp/api-keys/view.tsx
  - apps/web/src/app/dashboard/mcp/page.tsx
  - apps/web/src/app/dashboard/mcp/scripts/view.tsx

My first attempt at these used naive line-dedup inside import blocks and made
things WORSE (58 -> 117 errors, broken JSX closing tags). Reverted immediately
via `git checkout --`. Do NOT repeat that approach.

Correct method: reconstruct each import block from the two stages
(`git show :2:file` / `git show :3:file`) rather than deduping the merged text.
The union produced genuinely duplicated identifier lists, so the block needs
rebuilt, not filtered.

Go side is fully clean (go build + go vet). TypeScript is the last gap.
