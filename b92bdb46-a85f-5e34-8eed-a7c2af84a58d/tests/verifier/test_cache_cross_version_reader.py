"""Reader checks for caches that earlier fontconfig releases wrote.

Each case builds its own font directories, cache directories and configuration in a temporary
directory, writes caches with an earlier release's tools and with the current tools, and then
checks what the current tools list, match or write; the mixed-cache case also writes a small
font of its own. The cases run beside
test_cache_cross_version.py, in the same environment: FC_BASELINE_BUILDDIR and
FC_BASELINE_CACHE_VERSION name the earlier release of the run, and FC_BASELINE_NEWER_BUILDDIR
with FC_BASELINE_NEWER_CACHE_VERSION name a second, newer earlier release when the run carries
one. They reuse that file's helpers and fixtures and the tree's own test fonts.
"""

import os
import shutil
from pathlib import Path
from tempfile import TemporaryDirectory

import pytest

from fctest import FcTest
from test_cache_cross_version import (  # noqa: F401 (fixtures are requested by name)
    GENERICFAMILY_GUARANTEED_VERSION,
    _cache_files_with_suffix,
    _cache_suffix,
    _make_fctest,
    _read_cache_version_field,
    _require_supported_baseline,
    _snapshot_cache_inodes,
    baseline_builddir,
    baseline_cache_version,
    current_cache_mincompat,
    current_cache_version,
    fcfont,
)

# The first cache version that records the version of the fontconfig that wrote it.
FC_VERSION_RECORDED = 10
# A real modification time unlike any time a cache written during the run records.
OLD_TIME = 1_000_000_000
# A family the tree's curated generic-family data lists as monospace, and in no other class.
CLASSIFIED_FAMILY = "Terminus"

WIN32 = pytest.mark.skipif(os.getenv("EXEEXT", "") != "", reason="not working on Win32")


def _base(request, prefix):
    td = TemporaryDirectory(prefix=prefix)
    request.addfinalizer(td.cleanup)
    return Path(td.name)


def _conf(base, name, fontdirs, cachedirs, include=None):
    p = base / name
    inc = f'<include ignore_missing="no">{include}</include>' if include else ""
    dirs = "".join(f"<dir>{d}</dir>" for d in fontdirs)
    cds = "".join(f"<cachedir>{c}</cachedir>" for c in cachedirs)
    p.write_text(f"<fontconfig>{inc}{dirs}{cds}</fontconfig>")
    return str(p)


def _run_ok(runs, what):
    out = ""
    for ret, stdout, stderr in runs:
        assert ret == 0, f"{what} failed ({ret}): {stdout}{stderr}"
        out = stdout
    return out


def _cache(tool, conf, fontdir, what):
    tool._env["FONTCONFIG_FILE"] = conf
    _run_ok(tool.run_cache([str(fontdir)]), what)


def _listed(tool, conf):
    tool._env["FONTCONFIG_FILE"] = conf
    out = _run_ok(tool.run_list(["-f", "%{file}\n"]), "current fc-list")
    return sorted(Path(line).name for line in out.splitlines() if line.strip())


def _regular(cachedir, version):
    found = _cache_files_with_suffix(cachedir, _cache_suffix(version))
    return [c for c in found if not c.is_symlink()]


def _written_by(cachedir, version, what):
    caches = _regular(cachedir, version)
    assert caches, f"{what} wrote no .cache-{version}"
    for c in caches:
        assert _read_cache_version_field(c) == version, (
            f"{c.name}: {what} wrote version != {version}"
        )
    return caches


def _drop_links(cachedir):
    for c in Path(cachedir).iterdir():
        if c.is_symlink():
            c.unlink()


def _swap(fontdir, out, into):
    (fontdir / out.name).unlink()
    shutil.copy(into, fontdir / into.name)


def _supported(old_cv, new_cv, mincompat):
    if old_cv == new_cv:
        pytest.skip("baseline shares the current cache version")
    _require_supported_baseline(old_cv, mincompat)


def _newer_baseline():
    builddir = os.environ.get("FC_BASELINE_NEWER_BUILDDIR")
    version = os.environ.get("FC_BASELINE_NEWER_CACHE_VERSION")
    if not builddir or not version:
        pytest.skip("runs once per grading run, in the run that carries a newer earlier release")
    return builddir, int(version)


def _write_classified_font(fontdir):
    """Write a one-glyph BDF font whose family the curated generic-family lists name.

    The current scanner gives it the generic family monospace. At 30 px, with a single glyph,
    it loses every tie on language and size to the tree's two test fonts.
    """
    rows = ["FFFF"] + ["8001"] * 28 + ["FFFF"]
    lines = [
        "STARTFONT 2.1",
        f"FONT -misc-{CLASSIFIED_FAMILY}-Medium-R-Normal--30-300-72-72-C-160-ISO10646-1",
        "SIZE 30 72 72",
        "FONTBOUNDINGBOX 16 30 0 -6",
        "STARTPROPERTIES 14",
        f'FAMILY_NAME "{CLASSIFIED_FAMILY}"',
        'WEIGHT_NAME "Medium"',
        'SLANT "R"',
        'SETWIDTH_NAME "Normal"',
        "PIXEL_SIZE 30",
        "POINT_SIZE 300",
        "RESOLUTION_X 72",
        "RESOLUTION_Y 72",
        'SPACING "C"',
        "AVERAGE_WIDTH 160",
        'CHARSET_REGISTRY "ISO10646"',
        'CHARSET_ENCODING "1"',
        "FONT_ASCENT 24",
        "FONT_DESCENT 6",
        "ENDPROPERTIES",
        "CHARS 1",
        "STARTCHAR A",
        "ENCODING 65",
        "SWIDTH 533 0",
        "DWIDTH 16 0",
        "BBX 16 30 0 -6",
        "BITMAP",
        *rows,
        "ENDCHAR",
        "ENDFONT",
    ]
    path = Path(fontdir) / "classified.bdf"
    path.write_text("\n".join(lines) + "\n")
    return path


@WIN32
def test_cached_fonts_listed_after_removal(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """The reporter's layout, with the cached font gone from the directory.

    A font directory with modification time zero; the first cache directory holds an
    out-of-date current-format cache made from another font, the last one the earlier
    release's cache. The font that cache records is then removed and the directory's time set
    back to zero, so listing it proves the cache was read rather than the directory rescanned.
    """
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    stale, cached = Path(fcfont.fonts[0]), Path(fcfont.fonts[1])
    base = _base(request, "fc562list.")
    fontdir, first, last = base / "fonts", base / "first", base / "last"
    for d in (fontdir, first, last):
        d.mkdir()
    cur = FcTest()
    old = _make_fctest(baseline_builddir)

    shutil.copy(stale, fontdir / stale.name)
    _cache(cur, _conf(base, "first.conf", [fontdir], [first]), fontdir, "current fc-cache")
    _written_by(first, new_cv, "current fc-cache")
    _swap(fontdir, stale, cached)
    _cache(old, _conf(base, "last.conf", [fontdir], [last]), fontdir, "baseline fc-cache")
    _written_by(last, old_cv, "baseline fc-cache")

    (fontdir / cached.name).unlink()
    for p in [fontdir, *first.glob("*"), *last.glob("*")]:
        os.utime(p, (0, 0))
    query = _conf(base, "query.conf", [fontdir], [first, last])
    snap = _snapshot_cache_inodes(first) | _snapshot_cache_inodes(last)
    files = _listed(cur, query)
    assert snap == _snapshot_cache_inodes(first) | _snapshot_cache_inodes(last), (
        "fc-list wrote a cache"
    )
    assert cached.name in files, f"the earlier release's cache was not read; fc-list saw {files}"
    assert stale.name not in files, f"the out-of-date cache was used; fc-list saw {files}"


@WIN32
def test_older_cache_beside_rejected_current(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """One cache directory: an out-of-date current-format cache beside a valid older one.

    The font directory has a real modification time. The current-format cache was written
    before the directory changed; the earlier release's cache was written after, into the
    same cache directory. The older cache is current and must be used as it is.
    """
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    before, after = Path(fcfont.fonts[0]), Path(fcfont.fonts[1])
    base = _base(request, "fc562beside.")
    fontdir, cachedir = base / "fonts", base / "cache"
    for d in (fontdir, cachedir):
        d.mkdir()
    conf = _conf(base, "fonts.conf", [fontdir], [cachedir])
    cur = FcTest()
    old = _make_fctest(baseline_builddir)

    shutil.copy(before, fontdir / before.name)
    _cache(cur, conf, fontdir, "current fc-cache")
    _written_by(cachedir, new_cv, "current fc-cache")
    _drop_links(cachedir)
    _swap(fontdir, before, after)
    os.utime(fontdir, (OLD_TIME, OLD_TIME))
    _cache(old, conf, fontdir, "baseline fc-cache")
    _written_by(cachedir, old_cv, "baseline fc-cache")
    assert _regular(cachedir, new_cv), "the current-format cache is gone"

    snap = _snapshot_cache_inodes(cachedir)
    files = _listed(cur, conf)
    assert snap == _snapshot_cache_inodes(cachedir), "fc-list wrote a cache"
    assert files == [after.name], f"fc-list saw {files}"


@WIN32
def test_fc_cat_names_cache_file(request, current_cache_version, fcfont):
    """fc-cat -v names the cache file it read for a font directory."""
    _newer_baseline()
    font = Path(fcfont.fonts[0])
    base = _base(request, "fc562cat.")
    fontdir, cachedir = base / "fonts", base / "cache"
    for d in (fontdir, cachedir):
        d.mkdir()
    shutil.copy(font, fontdir / font.name)
    cur = FcTest()
    conf = _conf(base, "fonts.conf", [fontdir], [cachedir])
    _cache(cur, conf, fontdir, "current fc-cache")
    written = _written_by(cachedir, current_cache_version, "current fc-cache")
    assert len(written) == 1, f"current fc-cache wrote {written}"

    out = _run_ok(cur.run_cat(["-v", str(fontdir)]), "current fc-cat")
    named = [line.split(":", 1)[1].strip() for line in out.splitlines()
             if line.startswith("Cache:")]
    assert named, f"fc-cat -v printed no Cache line: {out[:400]}"
    shown = Path(named[0])
    assert shown.name == written[0].name and shown.exists() and os.path.samefile(
        shown, written[0]
    ), f"fc-cat -v names {named[0]}, not the cache file {written[0]}"


@WIN32
def test_newest_older_cache_wins(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """Two earlier releases' caches for one font directory in one cache directory.

    The font directory and both caches carry modification time zero, so both caches count as
    current. The newer release's cache records one font, the older release's another; the
    newer release's cache must be the one used.
    """
    newer_builddir, newer_cv = _newer_baseline()
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    assert old_cv < newer_cv < new_cv, (old_cv, newer_cv, new_cv)
    newer_font, older_font = Path(fcfont.fonts[1]), Path(fcfont.fonts[0])
    base = _base(request, "fc562newest.")
    fontdir, cachedir = base / "fonts", base / "cache"
    for d in (fontdir, cachedir):
        d.mkdir()
    conf = _conf(base, "fonts.conf", [fontdir], [cachedir])
    cur = FcTest()
    newer = _make_fctest(newer_builddir)
    older = _make_fctest(baseline_builddir)

    shutil.copy(newer_font, fontdir / newer_font.name)
    _cache(newer, conf, fontdir, "newer baseline fc-cache")
    _written_by(cachedir, newer_cv, "newer baseline fc-cache")
    _swap(fontdir, newer_font, older_font)
    _cache(older, conf, fontdir, "baseline fc-cache")
    _written_by(cachedir, old_cv, "baseline fc-cache")

    for p in [fontdir, *cachedir.glob("*")]:
        os.utime(p, (0, 0))
    snap = _snapshot_cache_inodes(cachedir)
    files = _listed(cur, conf)
    assert snap == _snapshot_cache_inodes(cachedir), "fc-list wrote a cache"
    assert files == [newer_font.name], (
        f"the newer release's cache was not the one used; fc-list saw {files}"
    )


@WIN32
def test_out_of_date_older_cache_unused(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """An earlier release's cache written before its directory last changed is not used.

    The font directory has a real modification time that differs from the one the cache
    recorded, so fc-list must list the font the directory holds now.
    """
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    if old_cv >= FC_VERSION_RECORDED:
        pytest.skip(
            f"baseline cache v{old_cv} records its writer's version; only a cache below "
            f"v{FC_VERSION_RECORDED} exercises this case"
        )
    before, after = Path(fcfont.fonts[0]), Path(fcfont.fonts[1])
    base = _base(request, "fc562stale.")
    fontdir, cachedir = base / "fonts", base / "cache"
    for d in (fontdir, cachedir):
        d.mkdir()
    conf = _conf(base, "fonts.conf", [fontdir], [cachedir])
    cur = FcTest()
    old = _make_fctest(baseline_builddir)

    shutil.copy(before, fontdir / before.name)
    _cache(old, conf, fontdir, "baseline fc-cache")
    _written_by(cachedir, old_cv, "baseline fc-cache")
    _swap(fontdir, before, after)
    os.utime(fontdir, (OLD_TIME, OLD_TIME))

    files = _listed(cur, conf)
    assert after.name in files and before.name not in files, (
        f"an out-of-date cache was used; fc-list saw {files}"
    )


@WIN32
def test_fc_cache_force_in_reporter_layout(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """fc-cache -f in the reporter's layout completes and leaves the older cache as it is.

    Both caches are written while the font directory carries modification time zero, so each
    records that time, as on the reporter's host.
    """
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    stale, cached = Path(fcfont.fonts[0]), Path(fcfont.fonts[1])
    base = _base(request, "fc562force.")
    fontdir, first, last = base / "fonts", base / "first", base / "last"
    for d in (fontdir, first, last):
        d.mkdir()
    cur = FcTest()
    old = _make_fctest(baseline_builddir)

    shutil.copy(stale, fontdir / stale.name)
    os.utime(fontdir, (0, 0))
    _cache(cur, _conf(base, "first.conf", [fontdir], [first]), fontdir, "current fc-cache")
    _written_by(first, new_cv, "current fc-cache")
    _swap(fontdir, stale, cached)
    os.utime(fontdir, (0, 0))
    _cache(old, _conf(base, "last.conf", [fontdir], [last]), fontdir, "baseline fc-cache")
    older = _written_by(last, old_cv, "baseline fc-cache")[0]
    for p in [*first.glob("*"), *last.glob("*")]:
        os.utime(p, (0, 0))
    content = older.read_bytes()

    cur._env["FONTCONFIG_FILE"] = _conf(base, "query.conf", [fontdir], [first, last])
    for ret, stdout, stderr in cur.run_cache(["-f", str(fontdir)]):
        assert ret == 0, f"current fc-cache -f failed ({ret}): {stdout}{stderr}"
        assert "failed to write cache" not in stdout + stderr, f"{stdout}{stderr}"
    assert older.exists() and not older.is_symlink(), (
        f"{older.name} is no longer a regular file"
    )
    assert older.read_bytes() == content, f"{older.name} was changed"


@WIN32
def test_mixed_cache_match(
    request, baseline_builddir, baseline_cache_version, current_cache_version,
    current_cache_mincompat, fcfont,
):
    """fc-match answers the same when some directories' caches come from an earlier release.

    Three font directories, one font each: the tree's two test fonts, whose families no curated
    list names, and a small font written here, whose family the curated lists name as monospace.
    Every cache is written by a tool whose configuration lists only the one font directory and
    only its own cache directory, so no tool run touches another directory's cache. The
    reference answers come from caches the current tools wrote for all three directories. Each
    mixed layout gives the written font and one test font caches the earlier release wrote, and
    the other test font a cache the current tools wrote, both ways round. Every generic query
    must give the reference answer.
    """
    old_cv, new_cv = baseline_cache_version, current_cache_version
    _supported(old_cv, new_cv, current_cache_mincompat)
    if old_cv >= GENERICFAMILY_GUARANTEED_VERSION:
        pytest.skip(
            f"baseline cache v{old_cv} already carries the genericfamily object; only a cache "
            f"below v{GENERICFAMILY_GUARANTEED_VERSION} exercises this case"
        )
    srcdir = os.environ.get("srcdir", str(Path(__file__).parents[1]))
    guessfamily = Path(srcdir) / "conf.d" / "48-guessfamily.conf"
    assert guessfamily.exists(), f"missing {guessfamily}"
    small, large = Path(fcfont.fonts[0]), Path(fcfont.fonts[1])
    base = _base(request, "fc562mixed.")
    dir_small, dir_large = base / "small", base / "large"
    dir_classified = base / "classified"
    for d, font in ((dir_small, small), (dir_large, large)):
        d.mkdir()
        shutil.copy(font, d / font.name)
    dir_classified.mkdir()
    _write_classified_font(dir_classified)
    cur = FcTest()
    old = _make_fctest(baseline_builddir)
    fontdirs = [dir_small, dir_large, dir_classified]

    def write(tool, cachedir, fontdir, what):
        cachedir.mkdir(exist_ok=True)
        conf = _conf(base, f"w_{cachedir.name}_{fontdir.name}.conf", [fontdir], [cachedir])
        _cache(tool, conf, fontdir, what)

    def answers(name, cachedirs):
        cur._env["FONTCONFIG_FILE"] = _conf(
            base, f"q_{name}.conf", fontdirs, cachedirs, include=guessfamily
        )
        out = {}
        for query in ("serif", "sans-serif", "monospace"):
            stdout = _run_ok(cur.run_match(["-f", "%{file}", query]), f"fc-match {query!r}")
            out[query] = Path(stdout.strip()).name if stdout.strip() else ""
        return out

    reference_cd = base / "cache_reference"
    for d in fontdirs:
        write(cur, reference_cd, d, "current fc-cache")
    reference = answers("reference", [reference_cd])
    assert all(reference.values()), f"fc-match gave no answer: {reference}"

    diffs = {}
    for older_dir, newer_dir in ((dir_small, dir_large), (dir_large, dir_small)):
        older_cd = base / f"cache_{older_dir.name}_older"
        classified_cd = base / f"cache_classified_with_{older_dir.name}"
        newer_cd = base / f"cache_{newer_dir.name}_newer"
        write(old, older_cd, older_dir, "baseline fc-cache")
        _written_by(older_cd, old_cv, "baseline fc-cache")
        write(old, classified_cd, dir_classified, "baseline fc-cache")
        _written_by(classified_cd, old_cv, "baseline fc-cache")
        write(cur, newer_cd, newer_dir, "current fc-cache")
        got = answers(f"{older_dir.name}_older", [older_cd, classified_cd, newer_cd])
        if got != reference:
            diffs[older_dir.name] = got
    assert not diffs, f"reference {reference}; with an earlier release's caches {diffs}"
