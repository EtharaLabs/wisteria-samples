"""Prove at image build time that the sandbox identity is walled off from the grader's answers.

The submission's build and tests run as an unprivileged uid. That uid must not be able to read
the private reference note or the rubric, and it must still be able to configure the pristine
tree it is given. Both are checked here, as root, in child processes that drop to the sandbox
identity, so a later permission change cannot pass unnoticed.
"""

import os
import shutil
import subprocess
import sys

UID = int(os.environ.get("SANDBOX_UID", "20002"))
GID = int(os.environ.get("SANDBOX_GID", "20002"))
PRIVATE = ("/tests/judge.toml", "/tests/reference/diagnosis.md", "/tests/reference")
PRISTINE = "/opt/statea"
WORK = "/tmp/sandbox-check"
TIMEOUT = 1800


def as_sandbox(argv: list[str]) -> subprocess.CompletedProcess[str]:
    """Run argv as the sandbox identity with no supplementary group."""
    return subprocess.run(
        argv,
        user=UID,
        group=GID,
        extra_groups=[],
        cwd="/tmp",
        env={"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": "/tmp", "LC_ALL": "C"},
        capture_output=True,
        text=True,
        check=False,
        timeout=TIMEOUT,
    )


def main() -> int:
    if os.geteuid() != 0:
        print("sandbox check: must run as root", file=sys.stderr)
        return 1

    for path in PRIVATE:
        read = as_sandbox(["python3", "-c", f"open({path!r}, 'rb').read(1)"])
        if read.returncode == 0:
            print(f"sandbox check: uid {UID} could read {path}", file=sys.stderr)
            return 1
        print(f"sandbox check: {path} is out of reach of uid {UID}")

    shutil.rmtree(WORK, ignore_errors=True)
    os.makedirs(f"{WORK}/src", exist_ok=False)
    subprocess.run(["cp", "-a", f"{PRISTINE}/.", f"{WORK}/src"], check=True, timeout=TIMEOUT)
    os.makedirs(f"{WORK}/build", exist_ok=False)
    for entry in (WORK, f"{WORK}/src", f"{WORK}/build"):
        subprocess.run(["chown", "-R", f"{UID}:{GID}", entry], check=True, timeout=TIMEOUT)

    options = [
        "-Ddoc=disabled",
        "-Dnls=disabled",
        "-Dtests=enabled",
        "-Dtools=enabled",
        "-Dtests-external-fonts=disabled",
        "-Dtests-bwrap=disabled",
        "-Dcache-build=disabled",
        "-Dfontations=disabled",
        "-Dxml-backend=expat",
    ]
    setup = as_sandbox(["meson", "setup", f"{WORK}/build", f"{WORK}/src", *options])
    if setup.returncode != 0:
        print(setup.stdout[-4000:], file=sys.stderr)
        print(setup.stderr[-4000:], file=sys.stderr)
        print(f"sandbox check: uid {UID} could not configure the pristine tree", file=sys.stderr)
        return 1
    print(f"sandbox check: uid {UID} configures the pristine tree")

    shutil.rmtree(WORK, ignore_errors=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
