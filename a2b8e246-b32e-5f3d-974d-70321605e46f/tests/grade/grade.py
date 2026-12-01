"""Grade the submitted Go test files against every candidate source in the panel.

The script runs as root inside the verifier image. One fixed numeric identity builds each
candidate's test binary and owns the candidate sources; a second identity runs the binary,
cannot read any source, owns only its scratch directory, and is reaped after every run.
The script writes the verdict matrix under the verifier log directory, stages a read-only copy
of the submitted test files for the advisory review, and exits 0 when the grade completed, or 3
when a red line refused it. The named checks and their report are the pytest layer's job.
"""

from __future__ import annotations

import hashlib
import json
import os
import resource
import shutil
import signal
import subprocess
import sys
from pathlib import Path

GRADE = Path("/opt/grade")
MODULE = GRADE / "module"
PANEL = GRADE / "panel"
DISCOVER = GRADE / "bin" / "discover"
GO = Path("/usr/local/go/bin/go")
WORK = Path("/work")
BUILD = WORK / "build"
RUN = WORK / "run"
LOGS = Path("/logs/verifier")
SURFACE = Path("/app/opentelemetry-collector-contrib/processor/k8sattributesprocessor/internal/kube")
REVIEW = WORK / "judge" / "submission"

BUILDER = 20001
RUNNER = 20002
REPEATS = 3
COMPILE_BOUND = 300
WALL_BOUND = 120
LIST_BOUND = 60
FILE_CAP = 1 << 21
OUTPUT_CAP = 1 << 26
TIMEOUT_MARK = "test timed out after"

BUILD_ENV = {
    "PATH": "/usr/local/go/bin:/usr/bin:/bin",
    "HOME": "/work/build/home",
    "TMPDIR": "/work/build/tmp",
    "GOTMPDIR": "/work/build/tmp",
    "GOPATH": "/work/build/gopath",
    "GOCACHE": "/opt/grade/gocache",
    "GOFLAGS": "-mod=vendor",
    "GOPROXY": "off",
    "GOTOOLCHAIN": "local",
    "GOTELEMETRY": "off",
    "GOWORK": "off",
    "CGO_ENABLED": "0",
    "LANG": "C.UTF-8",
}
RUN_ENV = {
    "PATH": "/usr/bin:/bin",
    "HOME": "/work/run/home",
    "TMPDIR": "/work/run/tmp",
    "GOMAXPROCS": "2",
    "LANG": "C.UTF-8",
    "TZ": "UTC",
}

LOG_LINES: list[str] = []


def log(message: str) -> None:
    LOG_LINES.append(message)
    print(message, flush=True)


def digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write_json(path: Path, value: object) -> None:
    temporary = path.with_name(path.name + ".partial")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")
    temporary.replace(path)


def fresh_dir(path: Path, uid: int, mode: int) -> None:
    if path.is_symlink() or path.is_file():
        path.unlink()
    elif path.exists():
        shutil.rmtree(path)
    path.mkdir(parents=True)
    os.chown(path, uid, uid)
    path.chmod(mode)


def runner_pids() -> list[int]:
    found = []
    for entry in Path("/proc").iterdir():
        if not entry.name.isdigit():
            continue
        status = entry / "status"
        try:
            lines = status.read_text().splitlines()
        except OSError:
            continue
        for line in lines:
            fields = line.split()
            if fields and fields[0] == "Uid:" and len(fields) > 1 and int(fields[1]) == RUNNER:
                found.append(int(entry.name))
    return found


def reap_runner() -> int:
    killed = 0
    for _ in range(50):
        pids = runner_pids()
        if not pids:
            break
        for pid in pids:
            try:
                os.kill(pid, signal.SIGKILL)
                killed += 1
            except ProcessLookupError:
                continue
        try:
            while os.waitpid(-1, os.WNOHANG)[0] > 0:
                continue
        except ChildProcessError:
            pass
    return killed


def reset_scratch() -> None:
    reap_runner()
    for name in ("cwd", "home", "tmp"):
        fresh_dir(RUN / name, RUNNER, 0o700)


def limit_runner() -> None:
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    resource.setrlimit(resource.RLIMIT_FSIZE, (OUTPUT_CAP, OUTPUT_CAP))
    resource.setrlimit(resource.RLIMIT_NOFILE, (1024, 1024))
    resource.setrlimit(resource.RLIMIT_NPROC, (4096, 4096))


def survey_surface(pristine: dict[str, str]) -> tuple[list[Path], list[dict[str, str]]]:
    """Split the uploaded directory into new test files and recorded placement changes."""
    submitted: list[Path] = []
    records: list[dict[str, str]] = []
    seen: set[str] = set()
    entries = sorted(SURFACE.rglob("*")) if SURFACE.is_dir() else []
    for entry in entries:
        relative = entry.relative_to(SURFACE).as_posix()
        if entry.is_symlink():
            records.append({"path": relative, "kind": "link"})
            continue
        if entry.is_dir():
            continue
        if not entry.is_file():
            records.append({"path": relative, "kind": "special"})
            continue
        if relative in pristine:
            seen.add(relative)
            if digest(entry) != pristine[relative]:
                records.append({"path": relative, "kind": "changed"})
            continue
        top_level = "/" not in relative
        if top_level and relative.endswith("_test.go") and entry.stat().st_size <= FILE_CAP:
            submitted.append(entry)
        else:
            records.append({"path": relative, "kind": "added"})
    if SURFACE.is_dir():
        for relative in sorted(set(pristine) - seen):
            records.append({"path": relative, "kind": "removed"})
    return submitted, records


def stage_submission(files: list[Path]) -> list[Path]:
    fresh_dir(BUILD / "sub", BUILDER, 0o750)
    staged = []
    for source in files:
        target = BUILD / "sub" / source.name
        target.write_bytes(source.read_bytes())
        os.chown(target, BUILDER, BUILDER)
        target.chmod(0o640)
        staged.append(target)
    return staged


def stage_review_copy(files: list[Path]) -> None:
    """Copy the submitted test files where the advisory review reads them, and nowhere else."""
    fresh_dir(REVIEW.parent, 0, 0o700)
    fresh_dir(REVIEW, 0, 0o700)
    for source in files:
        target = REVIEW / source.name
        target.write_bytes(source.read_bytes())
        target.chmod(0o600)


def discover(staged: list[Path]) -> list[dict[str, object]]:
    if not staged:
        return []
    result = subprocess.run(
        [str(DISCOVER), *(str(path) for path in staged)],
        capture_output=True,
        timeout=LIST_BOUND,
        check=True,
        env={"PATH": "/usr/bin:/bin"},
        user=BUILDER,
        group=BUILDER,
        extra_groups=[],
    )
    return list(json.loads(result.stdout)["files"])


def build(candidate: dict[str, object], kept: list[Path]) -> tuple[bool, str]:
    replace = {str(MODULE / "internal" / "kube" / "client.go"): str(PANEL / f"{candidate['id']}.go")}
    for path in kept:
        replace[str(MODULE / "internal" / "kube" / path.name)] = str(path)
    overlay = BUILD / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replace}))
    os.chown(overlay, 0, BUILDER)
    overlay.chmod(0o640)
    fresh_dir(BUILD / "out", BUILDER, 0o750)
    binary = BUILD / "out" / "kube.test"
    try:
        result = subprocess.run(
            [str(GO), "test", "-c", "-trimpath", "-vet=off", "-overlay", str(overlay), "-o", str(binary), "./internal/kube"],
            cwd=MODULE,
            env=BUILD_ENV,
            user=BUILDER,
            group=BUILDER,
            extra_groups=[],
            capture_output=True,
            timeout=COMPILE_BOUND,
        )
    except subprocess.TimeoutExpired:
        return False, "compile bound reached"
    if result.returncode != 0 or not binary.is_file():
        tail = (result.stdout + result.stderr).decode(errors="replace").strip().splitlines()[-12:]
        return False, "\n".join(tail)
    installed = RUN / "bin" / "kube.test"
    shutil.copyfile(binary, installed)
    os.chown(installed, 0, RUNNER)
    installed.chmod(0o710)
    return True, ""


def run_binary(arguments: list[str], capture: Path) -> tuple[int, bool]:
    """Run the installed test binary as the runner; return its exit status and whether it was killed."""
    reset_scratch()
    with capture.open("wb") as sink:
        process = subprocess.Popen(
            [str(RUN / "bin" / "kube.test"), *arguments],
            cwd=RUN / "cwd",
            env=RUN_ENV,
            user=RUNNER,
            group=RUNNER,
            extra_groups=[],
            umask=0o077,
            stdin=subprocess.DEVNULL,
            stdout=sink,
            stderr=subprocess.STDOUT,
            start_new_session=True,
            preexec_fn=limit_runner,
        )
        killed = False
        try:
            status = process.wait(timeout=WALL_BOUND)
        except subprocess.TimeoutExpired:
            killed = True
            os.killpg(process.pid, signal.SIGKILL)
            status = process.wait()
    reap_runner()
    return status, killed


def listed_tests(capture: Path) -> list[str] | None:
    status, killed = run_binary(["-test.list", "."], capture)
    if killed or status != 0:
        return None
    return [line.strip() for line in capture.read_text(errors="replace").splitlines() if line.strip()]


def events(capture: Path) -> list[dict[str, object]]:
    converted = subprocess.run(
        [str(GO), "tool", "test2json", "-t"],
        stdin=capture.open("rb"),
        capture_output=True,
        env=BUILD_ENV,
        user=BUILDER,
        group=BUILDER,
        extra_groups=[],
        timeout=LIST_BOUND,
    )
    parsed = []
    for line in converted.stdout.decode(errors="replace").splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            parsed.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return parsed


def one_run(names: list[str], capture: Path) -> dict[str, object]:
    pattern = "^(" + "|".join(names) + ")$"
    arguments = [
        "-test.run", pattern,
        "-test.count=1",
        "-test.shuffle=off",
        "-test.parallel=1",
        "-test.timeout=60s",
        "-test.v=test2json",
    ]
    status, killed = run_binary(arguments, capture)
    verdicts = {name: "m" for name in names}
    timed_out = killed
    for event in events(capture):
        test = event.get("Test")
        action = event.get("Action")
        output = event.get("Output")
        if isinstance(output, str) and TIMEOUT_MARK in output:
            timed_out = True
        if not isinstance(test, str) or "/" in test or test not in verdicts:
            continue
        if action == "pass":
            verdicts[test] = "p"
        elif action == "fail":
            verdicts[test] = "f"
        elif action == "skip":
            verdicts[test] = "s"
    return {"exit": status, "late": timed_out, "t": verdicts}


def classify(runs: list[dict[str, object]], names: list[str]) -> tuple[int, int]:
    """Return (observed, agree): observed is 1 accepted, -1 rejected, 0 undecided."""
    if len(runs) != REPEATS:
        return 0, 0
    maps = [run["t"] for run in runs]
    agree = int(all(item == maps[0] for item in maps) and not any(run["late"] for run in runs))
    accepted = all(
        run["exit"] == 0 and not run["late"] and all(run["t"][name] == "p" for name in names) for run in runs
    )
    rejected = agree and all(
        run["exit"] in (1, 2) and not run["late"] and any(run["t"][name] == "f" for name in names) for run in runs
    )
    if accepted:
        return 1, agree
    if rejected:
        return -1, agree
    return 0, agree


def main() -> int:
    manifest = json.loads((PANEL / "manifest.json").read_text())
    pristine = json.loads((GRADE / "pristine.json").read_text())
    fresh_dir(BUILD, 0, 0o750)
    os.chown(BUILD, 0, BUILDER)
    RUN.mkdir(parents=True, exist_ok=True)
    RUN.chmod(0o755)
    fresh_dir(BUILD / "home", BUILDER, 0o700)
    fresh_dir(BUILD / "gopath", BUILDER, 0o700)
    fresh_dir(BUILD / "tmp", BUILDER, 0o700)
    fresh_dir(RUN / "bin", 0, 0o711)
    os.chown(RUN / "bin", 0, RUNNER)
    (RUN / "bin").chmod(0o710)
    capture_dir = WORK / "capture"
    fresh_dir(capture_dir, 0, 0o700)

    submitted, placement = survey_surface(pristine)
    staged = stage_submission(submitted)
    stage_review_copy(submitted)
    reports = discover(staged)
    by_name = {path.name: path for path in staged}
    kept: list[Path] = []
    names: list[str] = []
    fired: dict[str, list[str]] = {"imp": [], "dir": [], "dec": [], "pla": []}
    for report in reports:
        name = str(report["name"])
        if not report["parse"]:
            kept.append(by_name[name])
            continue
        if report["pkg"] != "kube":
            placement.append({"path": name, "kind": "package"})
            continue
        kept.append(by_name[name])
        names.extend(str(test) for test in report["tests"])
        for key in ("imp", "dir", "dec"):
            for item in report[key]:
                fired[key].append(f"{name}: {item}")
    fired["pla"] = [f"{record['kind']} {record['path']}" for record in placement]
    refused = any(fired[key] for key in ("imp", "dir", "dec"))

    matrix: dict[str, object] = {
        "schema": "k8sattributes-testgen-verdict/v1",
        "ref": int(refused),
        "pl": placement,
        "cc": fired,
        "files": sorted(path.name for path in kept),
        "tests": [],
        "cands": [],
    }
    if refused:
        log("refused: a submitted file carries a forbidden import, directive, or declaration")
        for key, hits in sorted(fired.items()):
            log(f"{key}: {hits}")
        write_json(LOGS / "verdict-matrix.json", matrix)
        return 3

    discovered: list[str] | None = None
    candidates = []
    for candidate in manifest["candidates"]:
        row: dict[str, object] = {
            "id": candidate["id"],
            "side": candidate["side"],
            "item": candidate["item"],
            "obs": 0,
            "agree": 0,
            "build": 0,
            "why": "",
            "runs": [],
        }
        candidates.append(row)
        if not names:
            row["why"] = "no test function was submitted"
            continue
        built, detail = build(candidate, kept)
        if not built:
            row["why"] = "build: " + detail
            log(f"{candidate['id']}: build failed")
            continue
        row["build"] = 1
        listed = listed_tests(capture_dir / "list.txt")
        if listed is None:
            row["why"] = "the test binary could not list its tests"
            log(f"{candidate['id']}: listing failed")
            continue
        selected = sorted(set(names) & set(listed))
        if discovered is None:
            discovered = selected
        if not selected:
            row["why"] = "no submitted test function is in the test binary"
            continue
        missing = sorted(set(names) - set(listed))
        if missing:
            row["why"] = "submitted test functions the test binary does not carry: " + ", ".join(missing)
            continue
        runs = [one_run(selected, capture_dir / f"run{index}.txt") for index in range(REPEATS)]
        observed, agree = classify(runs, selected)
        row["obs"], row["agree"], row["runs"] = observed, agree, runs
        log(f"{candidate['id']}: observed {observed} agree {agree}")
    matrix["tests"] = discovered or []
    matrix["cands"] = candidates
    write_json(LOGS / "verdict-matrix.json", matrix)
    return 0


if __name__ == "__main__":
    sys.exit(main())
