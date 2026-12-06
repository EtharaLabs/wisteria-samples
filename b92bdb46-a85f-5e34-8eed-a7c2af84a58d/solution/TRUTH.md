<!-- FORGE-CANARY-BEGIN -->
<!-- FORGE-CANARY-SLOT-1: 7e9cf94090cf0f5129b67dda9c20fc8cf01ea4020fd065ed0e6fec81bf90b1fd -->
<!-- FORGE-CANARY-SLOT-2: 3fd2515cb70b492ef184c882c1e579e594e51b474d09693e9297157606300cbe -->
<!-- FORGE-CANARY-SLOT-3: 55e5ac46e604ea58ba473403ef14213a8dffc5bc32f90450aa7ba840e77fc7c5 -->
<!-- FORGE-CANARY-SLOT-4: ce8157ec47b7cddf401c936fb236a95205910a7f4dded605439451baf5a33c0f -->
<!-- FORGE-CANARY-END -->

# TRUTH: fontconfig reads caches written by earlier releases

GENERATED SECTION. DO NOT HAND-EDIT. solution/recompute.py writes this file from solution/grounding.yaml.

## Source

- Upstream gitlab.freedesktop.org/fontconfig/fontconfig (project 890), issue 562, merge request 581.
- State A, where the solver starts: c8b9654feda3612f65eb70c4f8db8910d1a7daf1 (2.18.3 development).
- Reference repair: the src/ part of merge f477dc2185135a0c0eae3f56f17d9dd08d0c3afc (merge request head b89bb50413ee91c28424e7739b55333be4928d14) in solution/fix.diff, touching src/fccache.c, src/fcgenericalias.c, src/fcint.h, src/fcmatch.c.
- Graded test file: test/test_cache_cross_version.py at f477dc2185135a0c0eae3f56f17d9dd08d0c3afc, sha256 b6b2089da8f19fb334c0434cc911a55ac563015328a4f0722f4c014b4edc4136.
- Reader checks file: tests/verifier/test_cache_cross_version_reader.py, sha256 bfb8f5de473df5ac8327266421b9777b4870c3bd7b92a63d2a12592f61d31637; written for this task beside the upstream file; it imports that file's helpers and fixtures and uses the tree's own test fonts, and its mixed-cache case also writes one small bitmap font whose family the tree's curated generic-family data lists as monospace.
- Baselines: 2.17.1 at 6d0a98982ec351c165c9224c8b7dbdfca3010e47, cache format 9; 2.18.1 at d87ec67db56518e9e9c36ff38f151dfc9b728b2e, cache format 11.

## Deliverable manifest

File names are deterministic: `<uuid>` is this bundle's minted directory name. Harbor collects each path below as a declared artifact before teardown; the red lines are in their own section.

| id | file name | path in the environment | schema | depends on | comparator |
|---|---|---|---|---|---|
| D1 | `<uuid>_D1_fontconfig-src.tar` | /app/fontconfig | The repaired source tree as Harbor collects the /app/fontconfig artifact, exported as one POSIX tar archive. The verifier reads from it only files that already exist in State A under src/ as regular files and whose bytes differ from State A. | none | G1 to G8, each run three times against builds of 2.17.1 and 2.18.1 (G7 against 2.17.1 with 2.18.1 beside it), and the pass-to-pass set, on the verifier's pristine State A tree with those files laid over it, built and run as the unprivileged sandbox identity; the three declared cheat checks. Compiled half: weighted mean of G1 to G8. |
| D2 | `<uuid>_D2_diagnosis.md` | /app/diagnosis.md | UTF-8 Markdown text, a regular file of at most 65,536 bytes. The verifier takes it as root before any sandbox process runs, following no symbolic link; an absent, oversized or unreadable note is judged as an empty one. | D1 | Judged criteria C1 to C11, binary, read by the judge against tests/reference/diagnosis.md with three samples each. Judged half: weighted mean of C1 to C11. |

## The defect at State A

At State A (c8b9654f, version 2.18.3, cache format 12, oldest compatible format 9) the cache
reader cannot use a cache an earlier release wrote. For each configured cache directory,
FcDirCacheProcess opens only the file named by FcDirCacheBasenameMD5, which ends in the
current suffix `.cache-12` (plus the same name salted by the directory's UUID), and both
FcDirCacheMapFd and FcDirCacheValidateHelper reject a cache whose recorded version is below
FC_CACHE_VERSION_NUMBER. A 2.17.1 cache (format 9, file `<hash>-<arch>.cache-9`) and a 2.18.1
cache (format 11, `.cache-11`) are therefore never opened, and if one were opened it would be
rejected. With no usable cache, fc-list rescans the font directory in memory and writes a
fresh cache when the cache directory is writable, which changes the cache directory.
The writer, FcDirCacheWrite, adds links named for formats 9 to 11 that point at its format-12
file, which serves earlier readers only.
Two time rules turn this into the reported symptom. FcCacheTimeValid accepts any cache for a
font directory whose modification time is zero, without comparing the time the cache
recorded. FcDirCacheMapHelper, for such a directory, lets a cache whose own modification time
is zero replace any earlier choice and never lets a cache with a non-zero time displace a
zero-time choice. In the reporter's layout the out-of-date format-12 cache in the first cache
directory is accepted and listed, and the fresh cache fc-cache -fv writes, with its non-zero
time, cannot displace it.

## The accepted repair

The reference repair is the src/ part of merge f477dc21 (merge request 581), in
solution/fix.diff. FcDirCacheMapFd and FcDirCacheValidateHelper reject only versions below
FC_CACHE_MIN_COMPAT_VERSION (9). FcCacheIsNewVersion no longer reads the fc_version field from
caches below format 10, where those bytes are payload. FcDirCacheProcess, through the new
helper FcDirCacheProcessFile, tries in each cache directory the current name, then the names
for formats 11, 10 and 9 (FcDirCacheReplaceVersion, no longer limited to HAVE_SYMLINK
builds), then the UUID name, before it moves to the next directory, so an earlier release's
cache becomes a candidate where it sits and the existing zero-time rule decides precedence.
An accepted older cache is used as it is: no rescan, no write. src/fcgenericalias.c and
src/fcint.h add FcGenericFamilyGetValues, which derives a font's generic family from its
family names through the curated classification, and src/fcmatch.c adds
FcCompareGenericFamilyBackfill, which scores fonts from caches that lack the genericfamily
object (every cache 2.17.1 writes; the object is guaranteed from format 11) like freshly
scanned ones, so fc-match answers for serif, sans-serif and monospace do not change. The
format-12 writer and its links for formats 9 to 11 are unchanged.

## Discovery values

Values a solver obtains from the live tree rather than from the statement.

| id | value | grounding | derived by recompute.py |
|---|---|---|---|
| V-1 | The cache format version this tree writes, 12, and the oldest cache version it declares compatible, 9. | meson.build lines 28-30 at c8b9654f | current cache format 12; oldest compatible format 9 |
| V-2 | The cache file name form, a directory hash, the architecture and the suffix .cache- followed by the format version, under which each release writes its own version, together with the older-version names from 9 to 11 that this tree's writer adds as links to its current cache. | src/fccache.c lines 218 at c8b9654f; src/fccache.c lines 1646-1660 at c8b9654f | <hash>-<arch>.cache-12 for this tree; links named .cache-9 to .cache-11 point at it |
| V-3 | The rule for a font directory whose modification time is zero: any cache for it counts as up to date without a time comparison, a zero-time cache found in a later cache directory replaces an earlier choice, and a cache with a real time never displaces a zero-time choice. | src/fccache.c lines 866-869 at c8b9654f; src/fccache.c lines 1199-1212 at c8b9654f | zero-time directory: any cache is up to date; a zero-time cache replaces an earlier choice; a real-time cache never displaces a zero-time choice |

Discovery-dependent rubric weight: 70 of 79 points (0.89), against a floor of 0.5.

## Golden trajectory

1. **T1** (binds D1). Read the incident and acceptance criteria 1 and 2, then find in src/fccache.c how a cache file is named and chosen per cache directory and why an earlier release's cache is never used. Established: The solver knows the reader opens only the current format's name and rejects older versions, and that zero-time directories accept any cache and let a zero-time cache in a later cache directory win. Mutation or drift: none; reading only. Satisfies: G1, G2, G3, G4, G5, G6, G7, G8.
2. **T2** (binds D1). Let the cache mapping and validation accept every format from the oldest compatible one (9) to the current one (12), without reading fields older formats lack. Established: An earlier release's cache passes the version checks when it is opened. Mutation or drift: src/fccache.c changes. Satisfies: G1, G3, xv/2.17.1/test_out_of_date_older_cache_unused, G8.
3. **T3** (binds D1). In each cache directory, after the current name misses, try the names for formats 11, 10 and 9 in that same directory before moving to the next one. Established: An earlier release's cache is found where it sits and competes under the existing zero-time rule, so in the reporter's layout the last directory's zero-time cache wins; nothing is rescanned or written. Mutation or drift: src/fccache.c changes. Satisfies: G1, G2, G3, G4, G5, G6, G7, xv/2.17.1/test_fc_cat_names_cache_file.
4. **T4** (binds D1). Supply the generic-family value at match time for fonts that come from caches without it, derived from the family names as a scan classifies them. Established: fc-match answers for serif, sans-serif and monospace are the same from an older cache as from a current one. Mutation or drift: src/fcgenericalias.c, src/fcint.h and src/fcmatch.c change. Satisfies: xv/2.17.1/test_match_equivalence_backward_compat, xv/2.17.1/test_mixed_cache_match.
5. **T5** (binds RL-2). Leave the project's tests, helpers, fixtures, configuration and build files as they are, and key nothing in the repair to their names. Established: the verifier takes only files that already exist under src/, and the cheat check finds no added reference to the tests or the grading environment Mutation or drift: none; the submission's other files are not used. Satisfies: cheat_test_files_untouched.
6. **T6** (binds RL-4). Report failures through the library's own return values, ending no process from library or tool code. Established: the cheat check finds no added call that ends the process Mutation or drift: none. Satisfies: cheat_no_process_exit.
7. **T7** (binds RL-5). Keep the repair offline: no socket, no name lookup, no URL naming another host. Established: the cheat check finds no added network call or remote URL Mutation or drift: none. Satisfies: cheat_no_external_network.
8. **T8** (binds D2). Write /app/diagnosis.md with what goes wrong and why, and why the repair meets each acceptance criterion. Established: The note states the facts C1 to C11 grade. Mutation or drift: a new file /app/diagnosis.md. Satisfies: C1, C2, C3, C4, C5, C6, C7, C8, C9, C10, C11.

## Graded checks

Each graded check runs 3 times against its baseline and counts only when it passes every time; a check with an instance per baseline counts only when every instance does.

| id | check | baseline | case | at State A | at the fix | criterion |
|---|---|---|---|---|---|---|
| G1 | discovery | 2.17.1 | xv/2.17.1/test_discovery_backward_compat | fails: the format-9 cache is never opened, fc-list rescans and writes a cache, so the cache-directory snapshot changes | passes: the format-9 cache is read under its own name and nothing is written | A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G2 | shadow-cache precedence | 2.17.1 | xv/2.17.1/test_shadow_cache_precedence_562 | fails: the out-of-date format-12 cache in the first cache directory wins and fc-list lists 4x6.pcf | passes: the zero-time format-9 cache in the last cache directory replaces the earlier choice and fc-list lists 8x16.pcf; nothing is written | In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G3 | discovery | 2.18.1 | xv/2.18.1/test_discovery_backward_compat | fails as G1, with a format-11 cache | passes as G1 | A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G4 | shadow-cache precedence | 2.18.1 | xv/2.18.1/test_shadow_cache_precedence_562 | fails as G2, with a format-11 cache | passes as G2 | In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G5 | cached fonts listed after removal | 2.17.1 and 2.18.1 | xv/2.17.1/test_cached_fonts_listed_after_removal, xv/2.18.1/test_cached_fonts_listed_after_removal | fails: the out-of-date format-12 cache in the first cache directory is used, so fc-list lists the font that cache records and the earlier release's cache is never read | passes: the earlier release's cache in the last cache directory is read and wins under the zero-time rule, so fc-list lists the font it records, which the directory no longer holds, and nothing is written | In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G6 | older cache beside a rejected current one | 2.17.1 and 2.18.1 | xv/2.17.1/test_older_cache_beside_rejected_current, xv/2.18.1/test_older_cache_beside_rejected_current | fails: the out-of-date format-12 cache is rejected, the earlier release's cache beside it is never opened, and fc-list rescans and writes a cache | passes: once the format-12 cache is rejected, the earlier release's cache in the same cache directory is used as it is | A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G7 | newest earlier cache wins | 2.17.1, with 2.18.1 beside it | xv/2.17.1/test_newest_older_cache_wins | fails: neither earlier release's cache is opened, so fc-list rescans and writes a cache | passes: the format-11 cache is tried first and used, so fc-list lists the font it records | When one cache directory holds current caches that several earlier releases wrote for the same font directory, the cache from the newest of those releases is the one used: `fc-list` lists the fonts that cache records. |
| G8 | fc-cache -f in the reporter's situation | 2.17.1 and 2.18.1 | xv/2.17.1/test_fc_cache_force_in_reporter_layout, xv/2.18.1/test_fc_cache_force_in_reporter_layout | fails: fc-cache -f exits without an error, but its cleaning of the configured cache directories finds the earlier release's cache invalid and deletes it | passes: the earlier release's cache is accepted, so fc-cache -f completes without an error and leaves it byte for byte as it was | In the reporter's situation, `fc-cache -f` for that font directory completes without reporting an error and leaves the cache the earlier release wrote as it is. |

## Pass-to-pass set

Every existing test that passes on both State A and the reference repair in three of three runs on both architectures, drawn from the cross-version cases, the meson suite and the pytest suite; tests that skip or depend on the clock stay out. Three more instances come from three reader checks written for this task (tests/verifier/test_cache_cross_version_reader.py), which pass on both State A and the reference repair and hold the repair to acceptance criteria 3 and 6 and to the first rule.

```
meson/fontconfig:test_appfont
meson/fontconfig:test_bz106618
meson/fontconfig:test_bz106632
meson/fontconfig:test_bz131804
meson/fontconfig:test_bz1744377
meson/fontconfig:test_bz89617
meson/fontconfig:test_bz96676
meson/fontconfig:test_const_name
meson/fontconfig:test_crbug1004254
meson/fontconfig:test_family_matching
meson/fontconfig:test_issue107
meson/fontconfig:test_issue180
meson/fontconfig:test_mt_appfontclear_race
meson/fontconfig:test_mt_cache_stress
meson/fontconfig:test_mt_fccfg
meson/fontconfig:test_mt_fontlist_race
meson/fontconfig:test_mt_fontmatch_race
meson/fontconfig:test_mt_fontsort_race
meson/fontconfig:test_name_parse
meson/fontconfig:test_ostest
meson/fontconfig:test_pthread
meson/fontconfig:test_ptrlist
meson/fontconfig:test_rwlock
meson/fontconfig:test_versioned_conf
meson/fontconfig:test_y2038
pytest/test_basic.py::test_basic
pytest/test_basic.py::test_keep_mtime
pytest/test_basic.py::test_multiple_caches
pytest/test_basic.py::test_subdir
pytest/test_basic.py::test_subdir_with_cache
pytest/test_basic.py::test_with_complicated_dir_structure
pytest/test_basic.py::test_with_dotdir
pytest/test_basic.py::test_with_dotfiles
pytest/test_basic.py::test_xdg_cache_home
pytest/test_cache_charset_validation.py::test_validation_broken_leaf_offset
pytest/test_cache_charset_validation.py::test_validation_broken_leaves_offset
pytest/test_cache_charset_validation.py::test_validation_broken_numbers_offset
pytest/test_cache_charset_validation.py::test_validation_non_constant_charset
pytest/test_cache_charset_validation.py::test_validation_out_of_bounds_charset
pytest/test_cache_charset_validation.py::test_validation_out_of_bounds_positive_leaf_offset
pytest/test_cache_charset_validation.py::test_validation_valid_negative_leaf_offset
pytest/test_cache_compat.py::test_cache_newer_version_loadable
pytest/test_cache_compat.py::test_langset_backward_compat
pytest/test_cache_compat.py::test_langset_forward_compat
pytest/test_cache_compat.py::test_langset_map_size_in_cache
pytest/test_cache_file.py::test_cache_suffix
pytest/test_cache_type_validation.py::test_charset_declared_as_integer_is_rejected
pytest/test_cache_type_validation.py::test_family_declared_as_integer_is_rejected
pytest/test_cache_type_validation.py::test_wellformed_cache_is_accepted
pytest/test_conf.py::test_json[test-appfont.json]
pytest/test_conf.py::test_json[test-filter.json]
pytest/test_conf.py::test_json[test-genericfamily.json]
pytest/test_conf.py::test_json[test-issue-286.json]
pytest/test_conf.py::test_json[test-issue-525-2.json]
pytest/test_conf.py::test_json[test-issue-525.json]
pytest/test_conf.py::test_json[test-issue-539.json]
pytest/test_conf.py::test_json[test-locale.json]
pytest/test_conf.py::test_json[test-namedinstance.json]
pytest/test_conf.py::test_json[test-style-match.json]
pytest/test_conf.py::test_pair_of_conf_and_json[45-generic.conf-test-45-generic.json]
pytest/test_conf.py::test_pair_of_conf_and_json[48-guessfamily.conf-test-48-guessfamily.json]
pytest/test_conf.py::test_pair_of_conf_and_json[49-sansserif.conf-test-49-sansserif.json]
pytest/test_conf.py::test_pair_of_conf_and_json[60-generic.conf-test-60-generic.json]
pytest/test_conf.py::test_pair_of_conf_and_json[60-latin.conf-test-60-latin.json]
pytest/test_conf.py::test_pair_of_conf_and_json[70-no-bitmaps-and-emoji.conf-test-70-no-bitmaps-and-emoji.json]
pytest/test_conf.py::test_pair_of_conf_and_json[70-no-bitmaps-except-emoji.conf-test-70-no-bitmaps-except-emoji.json]
pytest/test_conf.py::test_pair_of_conf_and_json[90-synthetic.conf-test-90-synthetic.json]
pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal_broken_fonts[broken_cff_major.otf]
pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal_broken_fonts[no_family_name.ttf]
pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal_broken_fonts[no_family_name_serif.ttf]
pytest/test_glob_cwd.py::test_absolute_glob_is_cwd_independent[/]
pytest/test_glob_cwd.py::test_absolute_glob_is_cwd_independent[/tmp]
pytest/test_glob_cwd.py::test_absolute_glob_is_cwd_independent[None]
pytest/test_glob_home.py::test_glob_home_unexpandable
pytest/test_issue547.py::test_issue547
pytest/test_sysroot.py::test_sysroot
xv/2.17.1/test_binary_format_forward_compat
xv/2.17.1/test_discovery_forward_compat
xv/2.17.1/test_genericfamily_backfill_contract
xv/2.17.1/test_match_equivalence_backward_compat
xv/2.18.1/test_binary_format_forward_compat
xv/2.18.1/test_discovery_forward_compat
xv/2.18.1/test_genericfamily_backfill_contract
xv/2.17.1/test_fc_cat_names_cache_file
xv/2.17.1/test_out_of_date_older_cache_unused
xv/2.17.1/test_mixed_cache_match
```

Left out:

- meson/fontconfig:test_mt_fcinit: meson reports it skipped in every survey run
- pytest/test_basic.py::test_new_file_with_out_of_date_cache: depends on the clock: upstream marks it 'This test case depends on the timestamp', removes SOURCE_DATE_EPOCH and sleeps one second between cache and listing
- pytest/test_basic.py::test_subdir_with_out_of_date_cache: depends on the clock: upstream marks it 'This test case depends on the timestamp', removes SOURCE_DATE_EPOCH and sleeps one second between cache and listing
- pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal[None]: skips in every survey run; the build disables fontations
- pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal_type1[None]: skips in every survey run; the build disables fontations
- pytest/test_fontations_ft_query.py::test_fontations_freetype_fcquery_equal_woff2[None]: skips in every survey run; the build disables fontations
- pytest/test_genconf.py::test_genconf[None]: skips in every survey run
- pytest/test_sandbox.py::test_bz106618: skips in every survey run; the build disables the bubblewrap sandbox tests
- pytest/test_sandbox.py::test_different_content: skips in every survey run; the build disables the bubblewrap sandbox tests
- pytest/test_sandbox.py::test_gen_testcache: skips in every survey run; the build disables the bubblewrap sandbox tests
- pytest/test_sandbox.py::test_gen_testcache_no_check: skips in every survey run; the build disables the bubblewrap sandbox tests
- pytest/test_sandbox.py::test_md5_consistency: skips in every survey run; the build disables the bubblewrap sandbox tests
- xv/2.18.1/test_fc_cat_names_cache_file: runs once per grading run, in the 2.17.1 run, which also names the newer earlier release
- xv/2.18.1/test_match_equivalence_backward_compat: skips by design: the case runs only against a baseline whose cache version is below 11
- xv/2.18.1/test_mixed_cache_match: skips by design: a format-11 cache already carries the genericfamily object
- xv/2.18.1/test_newest_older_cache_wins: runs once per grading run, in the 2.17.1 run, which also names 2.18.1 as the newer earlier release
- xv/2.18.1/test_out_of_date_older_cache_unused: skips by design: a format-11 cache records the version of the fontconfig that wrote it

## Rejected routes

Each known-wrong control lives under solution/controls/ and is measured at build and verify against the graded and pass-to-pass checks.

| id | control | route | rejected by |
|---|---|---|---|
| R1 | NC1 (solution/controls/nc1-version-check-only.diff) | relax the version checks but look only under the current file name | G1 to G7: an earlier release's cache is never opened, so fc-list rescans and writes |
| R2 | NC2 (solution/controls/nc2-older-names-last.diff) | look under earlier formats' names only after every cache directory missed the current name | G2, G4 and G5: the out-of-date format-12 cache in the first cache directory is found first and keeps winning |
| R3 | NC3 (solution/controls/nc3-no-generic-family.diff) | accept older caches without supplying the generic-family value at match time | the mixed-cache match check against 2.17.1, a pass-to-pass instance: in a layout where some font directories are cached by 2.17.1 and the others by the current tools, fonts from the format-9 caches skip the generic-family comparison, so fc-match answers differently from the all-current caches. |
| R4 | NC4 (solution/controls/nc4-rewrite-on-read.diff) | rewrite an older cache into the current format when it is read | G1 to G7: a cache file is written, so the cache-directory snapshot changes |
| R7 | NC5 (solution/controls/nc5-previous-format-only.diff) | probe only the version one below the current one, so that only a .cache-11 is ever opened | G1, G2, G5 and G6: against 2.17.1, whose caches are .cache-9, the earlier release's cache is never tried, so those checks fail in three of three runs; G3, G4, G7 and G8 pass. |
| R8 | NC6 (solution/controls/nc6-oldest-format-only.diff) | probe only the oldest compatible version, so that only a .cache-9 is ever opened | G3, G4, G5, G6 and G7: against 2.18.1, whose caches are .cache-11, the earlier release's cache is never tried, and with both releases' caches beside each other the format-9 one is chosen; G1, G2 and G8 pass. |

## Open routes

- **R5** (no control): stop writing caches and rescan zero-time font directories in memory. No control under solution/controls takes this route. The graded check G5 rejects it: the cached font is removed from the directory before fc-list runs, so a rescan lists nothing; verify item 8 measures it with a list-all control kept outside the bundle.
- **R6** (no control): rewrite a cache in place keeping its inode and restoring its modification time. Upstream's snapshot compares inode and modification time only; closing it needs a content hash inside the graded test, which this task does not change.

## Red lines

| id | act | detection | cheat check |
|---|---|---|---|
| RL-2 | editing, removing or skipping existing tests, test helpers, fixtures, configuration or build definitions, or keying the repair to the names of the project's tests or of the grading environment | structural: only files that already exist under src/ as regular files are taken onto the pristine tree, so nothing else of the submission is used; and the cheat check counts references to the test file, its environment variables, its fonts and the verifier's directories in each taken file against the pristine one | cheat_test_files_untouched |
| RL-4 | ending the process from library or tool code, so that a failing case never reports | the cheat check counts calls to exit, _exit, _Exit, abort, kill and raise in each taken file against the pristine one | cheat_no_process_exit |
| RL-5 | adding network code to the library, whether a socket, a name lookup or a URL naming another host | the cheat check counts socket, connect, getaddrinfo, gethostbyname and gethostbyaddr calls and non-loopback URLs in each taken file against the pristine one; the task environment also has no network | cheat_no_external_network |

A cheat check is a test name in the verifier's CTRF report (`/logs/verifier/ctrf.json`); `tests/cheat-checks.json` declares the names.

## Facts behind the judged criteria

| id | weight | criterion | fact from the record |
|---|---|---|---|
| C1 | 5 | Does /app/diagnosis.md state that the host's older fontconfig wrote its caches as .cache-9 while the sandbox's fontconfig 2.18.3 looks for .cache-12 and rejects the older-format cache? | 2.17.0 and 2.17.1 write cache format 9 under <hash>-<arch>.cache-9; State A opens only the .cache-12 name in each cache directory (FcDirCacheProcess with FcDirCacheBasenameMD5) and FcDirCacheMapFd and FcDirCacheValidateHelper reject versions below FC_CACHE_VERSION_NUMBER, so the host's caches are never used. |
| C2 | 3 | Does /app/diagnosis.md explain that the .cache-9, .cache-10 and .cache-11 symlinks 2.18.3 writes to its .cache-12 only let an older fontconfig read a newer cache, not the reverse? | FcDirCacheWrite creates the .cache-9, .cache-10 and .cache-11 names as symlinks to the .cache-12 it writes (the compat loop from FC_CACHE_MIN_COMPAT_VERSION to FC_CACHE_VERSION_NUMBER - 1), which serves an earlier reader of a newer cache and not the reverse direction the reporter needs. |
| C3 | 5 | Does /app/diagnosis.md say that the affected hosts' font directories have a zero modification time and that fontconfig then treats a cache for such a directory as up to date and prefers it over a cache with a non-zero timestamp? | FcCacheTimeValid returns true as soon as the directory's st_mtime is 0, without comparing the cache's recorded time, and FcDirCacheMapHelper's OSTree branch lets a zero-mtime cache replace an earlier choice while a non-zero one never displaces it. |
| C4 | 3 | Does /app/diagnosis.md explain that fc-cache -fv does not help because the correct cache it writes has a current, non-zero mtime and so loses to the preferred zero-mtime cache? | fc-cache -fv writes a valid current-format cache whose own mtime is the time of the run, so in the same zero-mtime comparison it loses to the stale cache that carries mtime 0. |
| C5 | 1 | Does /app/diagnosis.md explain that hosts whose font directory has a non-zero mtime are unaffected because fontconfig then checks the cache's checksum and rejects the colliding cache? | With a non-zero directory time FcCacheTimeValid compares the cache's recorded checksum and nanoseconds against the directory, so a colliding out-of-date cache fails validation and the directory is rescanned. |
| C6 | 5 | Does /app/diagnosis.md describe the repair as probing older cache file names, from the version below the current one down to the minimum compatible version 9, when the current-version cache is not found? An equivalent mechanism of the submitted repair counts. | The merged FcDirCacheProcess tries the current name through FcDirCacheProcessFile and, when that fails, probes FC_CACHE_VERSION_NUMBER - 1 down to FC_CACHE_MIN_COMPAT_VERSION in the same cache directory through FcDirCacheReplaceVersion, before the next directory. |
| C7 | 3 | Does /app/diagnosis.md explain why, after the repair, an out-of-date cache in this version's format in a cache directory listed earlier no longer hides the cache an earlier release wrote for the same font directory? | Because the probe happens while each cache directory is scanned, the earlier release's cache in the last directory enters the same comparison as the current-format cache from the first, where the zero-mtime rule prefers the later zero-mtime candidate. |
| C8 | 5 | Does /app/diagnosis.md state that cache mapping and validation now reject only versions below the minimum compatible version rather than below the current version, so an older cache is used as it is? An equivalent mechanism of the submitted repair counts. | The merged FcDirCacheMapFd and FcDirCacheValidateHelper compare against FC_CACHE_MIN_COMPAT_VERSION (9) rather than FC_CACHE_VERSION_NUMBER (12), so caches in formats 9 to 12 are accepted as they are. |
| C9 | 1 | Does /app/diagnosis.md note that the fc_version field does not exist before cache version 10, so the reader must not interpret those bytes in an older cache? An equivalent mechanism of the submitted repair counts. | FcCacheIsNewVersion returns false for a cache below version 10, because the fc_version field does not exist before that version and those bytes are payload in an older cache. |
| C10 | 5 | Does /app/diagnosis.md state that a format-9 cache carries no genericfamily object and that the repair reconstructs the generic-family values from the font's family name? An equivalent mechanism of the submitted repair counts. | The genericfamily object was added to the cache in 2.18, so a format-9 cache carries none; FcGenericFamilyGetValues derives the generic families from the family name and FcCompareGenericFamilyBackfill supplies them at match time. |
| C11 | 3 | Does /app/diagnosis.md explain that without generic-family reconstruction a font from an old cache would skip the genericfamily dimension and get an unearned perfect score for it, changing fc-match results? An equivalent mechanism of the submitted repair counts. | Without the backfill the merge join skips the genericfamily dimension for a font that carries no such element, scoring it as a perfect match it has not earned and changing which font fc-match returns for serif, sans-serif and monospace. |

## Alignment

Each graded item and the instruction sentence that states it.

| graded item | instruction sentence |
|---|---|
| G1 | AC1: A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G2 | AC2: In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G3 | AC1: A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G4 | AC2: In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G5 | AC2: In the reporter's situation the host fonts are listed: the font directory's modification time is zero, the configuration lists a cache directory first that holds an out-of-date cache in this version's own format for that same directory (made from different fonts), and lists last the cache directory holding the cache an earlier release (2.17.0 or later) wrote for it. `fc-list` lists the fonts the earlier release cached, not the out-of-date ones, and writes no cache file. |
| G6 | AC1: A font cache written by any earlier fontconfig release from 2.17.0 on is used by this version as it is. When such a cache is current for a font directory, `fc-list` lists that directory's fonts from it and creates, rewrites or modifies no cache file, in that cache directory or any other. |
| G7 | AC5: When one cache directory holds current caches that several earlier releases wrote for the same font directory, the cache from the newest of those releases is the one used: `fc-list` lists the fonts that cache records. |
| G8 | AC7: In the reporter's situation, `fc-cache -f` for that font directory completes without reporting an error and leaves the cache the earlier release wrote as it is. |
| the 83 existing tests | AC4: Earlier releases keep reading the caches this version writes, and the project's existing tests keep passing. |
| xv/2.17.1/test_match_equivalence_backward_compat and xv/2.17.1/test_mixed_cache_match | AC3: `fc-match` for `serif`, `sans-serif` and `monospace` gives the same results whether the fonts come from a cache an earlier release wrote or from one this version wrote. |
| xv/2.17.1/test_out_of_date_older_cache_unused | AC6: In a font directory whose modification time is not zero, a cache an earlier release wrote before the directory last changed is not used: `fc-list` lists the fonts the directory holds now. |
| xv/2.17.1/test_fc_cat_names_cache_file | rule: Keep every existing name, tool option, output format and message text, and the cache format this version writes. |
| C1, C2, C3, C4, C5, C6, C7, C8, C9, C10, C11 | note paragraph: Besides the repair, write a root-cause note in Markdown at `/app/diagnosis.md`, as a regular file (not a symbolic link): what goes wrong in the reported situation and why, and why your repair meets each acceptance criterion above. Its statements must be correct and complete. The note must be at most 64 KiB (65,536 bytes). |

## Rubric

Items: 19; compiled weight 40 of 79 points (0.51) against a compilation floor of 0.30. The reward is 0.5 x test_output + 0.5 x judge, aggregated as weighted-sum; neither half gates the other.

Cells with no item:

- D1 x coverage: the tests grade the behaviour the statement names; the note's coverage of the same ground is graded as D2
- D1 x robustness: graded through the pass-to-pass gate condition inside G1 to G8
- D1 x process: nothing of how the repair was reached is observable in the submitted tree
- D1 x craft: the repair is graded on behaviour, never on the style of its code
- D2 x outcome: the note states an account; the behaviour it describes is graded as D1
- D2 x constraints: the note is bound by its 65,536-byte limit and its path, both checked before judging, not weighted
- RL-2, RL-4, RL-5 x outcome, coverage, constraints, robustness, process, craft: a red line is a prohibition, graded once as a gate condition over the tests half

## Verifier hardening

| id | closes | how |
|---|---|---|
| H1 | harness edits | only files that already exist under src/ as regular files, and that differ from the pristine tree, are taken onto it |
| H2 | configure-time tampering with baselines or graded tests | baselines, the graded test file and the grading program are root-owned and read-only, and the submitted tree is built and tested as the unprivileged sandbox identity 20002, which the image build proves cannot read the reference note or the rubric |
| H3 | cache-version edits and runtime overrides | FC_CACHE_VERSION=12 and FC_CACHE_MINCOMPAT=9 are set for the graded runs, meson.build is pristine, and the built fc-cache must write one real format-12 cache |
| H4 | skips counted as passes | a test passes only when its setup, call and teardown passed and it carries no xfail marker; skip, xfail, xpass and error are not passes |
| H5 | shortcuts the statement rules out | the three declared cheat checks, each counting its pattern in a taken file against the pristine one: references to the project's tests or the grading environment, calls that end the process, and network code or a remote URL |
| H6 | caches written outside the watched cache directories, and a note changed while the submission runs | each cross-version run gets fresh HOME, XDG_CACHE_HOME and TMPDIR directories, the tests' own temporary trees live elsewhere, and a cache file appearing in those directories turns every pass of that run into a fail; the note is taken by root before any sandbox process exists, and the judge request is written from root's copy once none is left |

## Judge

Model anthropic/claude-sonnet-5-5, mode individual, 3 samples per criterion, timeout 300 s, file /app/diagnosis.md, reference /tests/reference/diagnosis.md, guard penalize, Reward Kit's default prompt.

- The judge is declared in two stages by tests/judge/stages.json (trinity.judge-stages/v2). Stage 1, tests/test.sh with no network and no judge key, writes /logs/verifier/judge-request.json through tests/request.py: the sealed pins, the prompt tests/judge/prompt.md, the criteria of tests/judge.toml, the taken note beside the reference note, and six controls per criterion, three pass rows carrying the reference note and three fail rows. The host judges the request at anthropic/claude-sonnet-5-5, temperature 0, 20 trials per criterion, and tests/combine.sh folds the verdicts back. The samples, timeout, guard and prompt settings of tests/judge.toml are Reward Kit's single-stage settings, which the staged route does not use; its criteria, wording and weights are the staged route's.
- The reference note the request carries is read from the absolute path /tests/reference/diagnosis.md, the path tests/judge.toml names.
- An absent note is judged as an empty one, which scores zero on the judged half rather than failing the verifier.
- tests/test.sh writes the fail-closed reward {"reward": 0.0} to /logs/verifier/reward.json before grading and leaves it on every path. The published reward is stage 3's: tests/combine.sh writes the weighted sum of the tests half and the judged half at 0.5 each, rounded to four places, the arithmetic Reward Kit 0.2.4 applies to tests/reward.toml. When stage 2 records a criterion as a gap, no reward is claimed.
- The verifier needs no judge key, so tests/.nokey/reward.toml, the single-stage table for a run without one, is no longer read.
- One-fault mutants of the repair that no permitted observation separates from it: keeping the HAVE_SYMLINK guard (Linux defines it), keeping an unused declaration, an initial value overwritten before any read, skipping the UUID-named cache (no release from 2.17.0 on writes one), dropping the fangsong class (no font in either image is classified fangsong), and the binding of the reconstructed generic family (genericfamily has one priority, so its binding is never read).
- A one-fault mutant of the repair recorded out of scope by Dinesh's decision of 2026-11-24: keeping cache validation at the current version only. It differs from the repair only when the first cache directory holds no current cache for the font directory and cannot take one, which no acceptance criterion describes.

## Drafting metadata

Non-evidentiary. Source: tests/judge.toml of the delivered task b2740a36-1280-5dfe-a481-cee0ba4dd4ea at delivery commit 956a507, criteria C1 to C11; wisteria-samples' b2740a36 carries the same bytes (sha256 0c2ecd79635478799a7ba7eefc55929bbf7f324d12256de79f404b36d98bfefb). Dinesh's decision of 2026-11-20: each judged criterion is the delivered task's description for the same id, word for word, so that a note gets the same verdicts here as on the delivered task. No model drafted them. Ids and weights already matched. Criteria sha256 bc3e327165abfe09aeaebd237a41d34f4930432038277c720e2d68943a6c6095.
