# Download

How agent binaries and agentbox's own releases are fetched, verified and
extracted. The `download` package knows nothing about agents, so the agent
installer and `self update` share one hardened path.

## Checksums

- A downloaded agent binary becomes executable inside the sandbox with every
  secret and directory mounted, so it is verified against a vendor-published
  SHA-256 before install whenever one exists for the exact asset we fetch. The
  archive is streamed to a temp file while hashed and is only extracted after
  the hash matches; a mismatch removes the temp file and fails the install. The
  checksum is fetched over the same channel as the binary, so this guards
  against a corrupted or partially-tampered release, not a full takeover of the
  host that serves both - the same trust model the Claude download already
  uses. An agent with no published checksum streams straight to extraction
  instead of buffering: buffering an archive we cannot verify would add latency
  without adding any safety.
- Coverage is dictated by what each vendor actually publishes for the asset we
  download, not by choice:
  - `claude` verifies a SHA-256 from its release manifest. It ships a bare
    binary, not an archive: `DownloadBinary` refuses it without a checksum,
    writes it next to its destination as a temp file and renames it into place.
  - `copilot`, `ralphex`, `pi`, and `codex` verify against the
    `SHA256SUMS`-style file in their GitHub release. A missing entry is a hard
    error, never a silent skip, so a truncated or wrong-version checksums file
    cannot downgrade to an unverified install. `pi` and `codex` download a
    whole archive, so the checksum covers the entire tree rather than one
    binary - `pi` because its binary loads siblings by relative path like
    `cursor`, `codex` because the package bundle is its only checksummed asset
    and it refuses to run outside that layout (see [agents](agents.md#layout)).
  - `opencode` and `cursor` are unverified: opencode checksums only its desktop
    builds, and cursor publishes nothing and has its version scraped from a
    live install script. Pinning hashes in-repo is not an option because the
    version is resolved live ("latest") on each install.
  - `self update` replaces the running binary, so it verifies against the
    release's goreleaser `checksums.txt` the same way, and validates the target
    version before it reaches a URL.
- A line of a checksums file is `<hex>  <name>`, and the name may carry a `*`
  prefix (binary mode).
- The latest release on GitHub, of an agent or of agentbox for `self update`,
  is read from the redirect of `/releases/latest`, not from the API, which has
  a rate limit. `self versions` lists releases, which only the API gives.

## Size limits

- Both the buffered download and the decompressed output are bounded by a fixed
  cap, so a gzip bomb or an endless stream can exhaust neither disk nor the
  host - the extractor fails closed once the limit is crossed.
- The cap is `MaxArtifactBytes`, 1 GiB, far above any real artifact. It goes on
  the gzip output, not only on the archive, because a gzip bomb is small on the
  wire. It is a variable, not a constant, so a test can lower it instead of
  building a huge archive.
- Text responses are capped too, so an endless response cannot fill memory:
  claude's version at 1 KiB; a checksums file, claude's manifest, cursor's
  install script and the release list of `self versions` at 1 MiB.

## Extraction

- Extraction is confined the same way. Every write goes through an `os.Root`
  opened on the destination, so a path that resolves outside it is refused by
  the kernel-level check rather than by a name comparison. Checking the entry
  name alone is not enough: the name is cleaned lexically, and an archive can
  decouple it from where the entry lands - a symlink entry pointing at the
  destination itself makes a later entry nested "under" it look contained while
  the write follows the link outside. Symlink entries are still rejected up
  front when their target is absolute or climbs out of the archive root,
  because `os.Root` guards traversal, not the link text an archive asks to
  store.
- An absolute link target is checked on its own, before the relative check:
  `filepath.Join` drops its leading `/`, so the joined path would look
  contained while the link stores the absolute target.
- That up-front check is lexical, so it cannot be the last word on a symlink:
  `x/up -> ..` followed by `leak -> x/up/../evil` cleans to a path inside the
  destination while really pointing at its parent, and the entry that decides
  it can come after the link. So once the entry loop ends, every symlink the
  archive created is probed again through the `os.Root` - the target text
  uncleaned, so the root resolves `..` against the real parent the way the
  kernel will - and one that lands outside is removed and fails the extraction.
  Only a target that resolves nowhere is left alone: it cannot escape, and
  archives legitimately name a target they never ship. A link that escapes is
  worth failing on even when nothing is written through it, because it stays in
  the installed tree for anything that later follows it.
- The second pass runs however the loop ends, a failing entry included - the
  entry that fails can be the one right after the escaping link, and returning
  early would leave that link on disk. The first error is the one returned, so
  the caller reads why extraction failed rather than a verification error
  standing in for it. Containment is therefore the extractor's own guarantee,
  not something a caller earns by deleting the destination on error.
- The single-binary path, used by copilot, opencode, ralphex and `self update`,
  does not open an `os.Root`: it reads only the regular file with the given
  name, skips every other entry, and writes it under a fixed name in the
  destination.
- When the whole archive is extracted, regular files, directories and symlinks
  are written. A pax global header is skipped: it holds metadata for the whole
  archive and no file ([quirks](../quirks.md#go)). Any other entry type - a
  hard link, a device node, a fifo - fails the extraction, so a changed
  upstream archive cannot quietly leave a broken install.
- File modes are masked with `0o777`: a setuid, setgid or sticky bit in the
  archive is dropped.
- Extracting the whole archive can strip leading path components, like
  `tar --strip-components=N`: cursor and pi need 1, codex's flat package
  needs 0.
- The progress reader wraps read errors but passes `io.EOF` through as it is:
  the gzip and tar readers compare the error with `io.EOF`, and a wrapped one
  breaks them ([quirks](../quirks.md#go)).
