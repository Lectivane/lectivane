# Contributing to Lectivane

We welcome reproducible bug reports, translations, documentation and code changes. English and French are both welcome.

1. For a new feature, describe the reader’s task and the expected result in a [discussion on an issue](https://github.com/Lectivane/lectivane/issues). Check for an existing report first. Report security issues [privately](SECURITY.md).
2. Work from a fork and a branch based on `main`. Keep changes focused. Use fictional libraries and throwaway accounts. Never include a real user’s details, tokens, books, logs or database.
3. Edit the embedded client in `lectivane-native/public/`. The source interface is French. Update English, Spanish, Italian and Portuguese in `lectivane-native/internal/core/locales/`. Keep the five READMEs in sync.
4. Enforce permissions on the server. Check an owner, two administrators with separate libraries and a reader for access changes. Add migrations at the end of the sequence. Test upgrades on temporary data.
5. Explain what changed, how to reproduce it, what you tested and any remaining limits. Include anonymised desktop and mobile examples for visual changes. Preserve keyboard access and legibility in both themes.

## Check a change

From the repository root with Go 1.27 and Node.js 24 or newer installed, use the following commands. Use an isolated environment with no live credentials.

```sh
cd lectivane-native
go mod download
go mod verify
go vet ./...
go test -mod=readonly ./...
go build -trimpath -buildvcs=false -o ../lectivane-check .
cd ..
docker compose config --quiet
docker compose build
```

Run `node scripts/licences.mjs` after changing Go dependencies or embedded credits and include the updated notices. When adding a dependency, identify its upstream source, version and license. Supply a test that would fail without your fix.

## Terms

By contributing, you confirm that you have the right to submit your work under the applicable [project terms](THIRD_PARTY_NOTICES.md). Code is licensed under GNU AGPL v3 only. Original documentation text is licensed under CC BY-SA 4.0. Preserve existing attribution, identify modified versions and date your changes. No copyright transfer is requested.
