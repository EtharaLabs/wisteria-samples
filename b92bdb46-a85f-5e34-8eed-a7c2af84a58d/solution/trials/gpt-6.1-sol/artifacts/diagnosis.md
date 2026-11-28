# Issue 562: host cache discovery and immutable directories

## What goes wrong

There are two different version numbers: the filename/header cache format
number and the `fc_version` identifying the fontconfig writer. This build writes
format 12; its declared compatibility floor is format 9, used by 2.17.0.

`FcDirCacheProcess` formerly constructed only the current MD5 filename (with a
UUID fallback only when that filename could not be opened). Thus the host's
older cache filename was never tried. Independently, both `FcDirCacheMapFd` and
`FcDirCacheValidateHelper` rejected header versions below the current format
number. Renaming an old cache therefore would not repair loading. The existing
backward compatibility links solve the opposite direction: older readers finding
newly written caches. They do not help a newer reader find older caches.

A second part of the problem is cache selection. `FcCacheTimeValid` deliberately
accepts a directory timestamp of zero without requiring its stored checksum to
match. OSTree deployments use zero directory timestamps, so an obsolete local
cache may pass this check as well as the supplied host cache. Merely trying more
filenames does not establish which cache should win. The former selection helper
also had a zero-directory-time branch which could replace the selected pointer
without unloading it when the incoming cache timestamp did not beat the previous
one. It could therefore leak cache references. A file timestamp cannot, in
general, prove freshness relative to an immutable deployment with a zero
directory timestamp.

Finally, older cached patterns can lack `genericfamily`, which the current
matcher ranks before weak family matches. Loading those patterns without
supplying that property can change generic font matches even though font
discovery has been repaired.

These are library cache discovery, validation, and pattern-consumption problems;
they do not require changing Flatpak paths or any tool interface. The reported
host/runtime version mismatch exercises the missing forward discovery. The
zero timestamps and competing local cache add the selection problem particular
to the reported deployment. This diagnosis does not require assuming that every
zero-timestamp directory is read-only, or that a new scan will necessarily find
zero fonts.

## Repair and selection rules

Only six existing source files are changed: `fccache.c`, `fcdir.c`, `fccfg.c`,
`fcfreetype.c`, `fcgenericalias.c`, and `fcint.h`.

* Cache lookup tries the existing current filename and all older suffixes down
  to `FC_CACHE_MIN_COMPAT_VERSION`. It checks both MD5 and available UUID names,
  even when a different name exists but is invalid. Path mapping, salts,
  architecture suffixes, and sysroots continue to use the existing helpers.
* Mapping and header validation use the compatibility floor, rather than the
  current writer format, as their lower bound. Mapping still performs the
  existing magic, size, offset/type, and timestamp checks. Existing acceptance
  of newer compatible header versions is preserved.
* Within each configured cache directory, usable candidates are ordered by
  writer `fc_version`, then header format, then cache file timestamp. Exact ties
  retain the first name encountered. This orders by release independently of
  creation order or filesystem enumeration. MD5 names precede UUID names for
  otherwise equal candidates of the same suffix.
* Across cache directories, a zero font-directory timestamp makes the last
  configured directory containing a usable cache authoritative. In particular,
  the host cache directory listed last overrides the obsolete local cache
  listed first. This is an explicit precedence rule for a situation where
  directory timestamps cannot determine freshness, and does not depend on cache
  file mtimes being zero. For nonzero directory timestamps, the most recent
  selected cache file timestamp wins; equal timestamps retain the first cache
  directory. Discarded/replaced mappings always lose their extra reference, even
  when two names resolve to the same inode.
* A cached pattern missing `genericfamily` is duplicated in memory and assigned
  that property using the very same classification function now called by the
  FreeType scanner. Existing properties remain intact. Filters see the completed
  pattern. Relocated filenames are updated in the private copy, and copied
  patterns have ordinary pattern ownership. Shared cached charsets retain their
  own cache references through the existing value-copy machinery. Mapped bytes
  and cache files remain unchanged.
* A forced directory read first looks for a usable cache. It retains that cache
  when it comes from an older format or writer and the font directory has a
  zero timestamp. Otherwise force still scans, including for this version's
  own caches.
  Header validation also recognizes the zero-timestamp convention, so it does
  not incorrectly report the retained cache as invalid.

## Acceptance criteria

1. **Use earlier caches without writing.** Formats from the compatibility floor
   through the current format are discoverable and accepted when current.
   Successful `FcDirCacheLoad` returns the existing cache, so normal directory
   reading does not enter UUID deletion, scanning, cache construction, or cache
   writing. Any missing generic classification is supplied only in memory.
   `fc-list` therefore creates or modifies no cache file in any cache directory.
   No cache upgrade, renaming, or compatibility-link creation is needed to read
   an old cache.
2. **Prefer the reporter's host fonts.** The zero-directory-time rule explicitly
   gives the last usable cache directory precedence. It therefore picks the
   earlier-release host cache over the obsolete format-12 local cache, including
   when their cache file mtimes are equal or in either order. The selected font
   set comes from the host cache and is not written back.
3. **Preserve generic matching.** For old patterns missing `genericfamily`, the
   shared classification produces the same values that this version's scanner
   assigns to those families. This restores the metadata the current matcher
   needs for serif, sans-serif, and monospace, without changing match priorities
   or cached files. Patterns already carrying classification retain it.
4. **Keep backward readers and existing behavior working.** The cache header,
   serialization, current output format number, object numbering, and writer's
   backward compatibility symlinks are unchanged. The extracted scanner
   classification has the same body and behavior. Existing checks on invalid
   cached values and ordinary directory freshness remain in place. Thus this
   repair does not change what older readers receive from the writer.
5. **Choose the newest earlier release.** Every compatible suffix is examined;
   selection within a cache directory compares the stored writer release before
   considering format and file time. An older release cannot displace a newer
   one merely because its cache file was touched later or visited later.
6. **Reject stale caches for changing directories.** For a nonzero directory
   timestamp, ordinary mapping still requires matching checksum seconds and,
   where supported, nanoseconds. An earlier-release cache does not qualify for
   the existing newer-writer exception. If it predates the directory's change,
   it is rejected and a scan discovers the actual current fonts.
7. **Forced refresh succeeds and preserves the old host cache.** The forced read
   retains the selected usable older zero-timestamp cache instead of rescanning and
   overwriting it. Header validation accepts that retained cache, and cache
   cleanup can load it rather than deleting it as an invalid format. The
   tool's existing cache-directory tagging may still create `CACHEDIR.TAG`;
   it does not alter the older font cache.

The precedence rules use explicit ordered traversal and comparisons; they do
not depend on random skip-list levels, pointer addresses, inode allocation,
filesystem enumeration, or favorable timestamp ordering.

## Verification

`ninja -C /app/fontconfig-build` succeeds with the supplied options and without
network access. The normal `meson test -C /app/fontconfig-build` run passed 25 C
tests and skipped one. Its Python entry could not start because this image's
pytest installation lacks the plugin providing `--tap`. Running the Python
suite directly from the source test directory, with the same non-network
selection and build environment but without `--tap`, passed 53 tests, skipped
12, and deselected two network tests. No test or build file was opened or
searched to implement the repair.

Independent temporary checks outside the source tree constructed cache fixtures
with format numbers 9, 10, 11, and 12 and independently selected writer versions
and font patterns. Repeated `fc-list` runs loaded them without changing directory
entries, file contents, inode, size, mode, mtime, or ctime in any configured cache
directory. These are synthetic compatibility fixtures, not executions of
historical fontconfig binaries.

Further checks exercised four opposing/equal cache timestamp combinations with
a stale current-format cache first and an older host cache last; forced refresh
preserved the host cache and returned success. Mixed earlier-release caches in
one directory chose the newest writer despite reverse file timestamps and
several creation orders. Generic matches agreed across all four fixture formats.
UUID discovery worked despite an invalid current MD5 cache. A stale format-9
cache for a nonzero-time directory was rejected, and an independently generated
BDF font was scanned and listed instead. The writer and its backward links were
left unchanged; actual historical reader binaries were not available for a
separate backward-reader execution check.
