"""Apply the candidate patches to the pristine client source at image build time.

Every patch must apply exactly, with no offset and no fuzz, and every applied result must
match the digest the manifest records. The script also records the digest of every file in
the pristine package directory, which the grade compares the uploaded directory against.
Any mismatch stops the image build.
"""

from __future__ import annotations

import hashlib
import json
import re
import sys
from pathlib import Path

HUNK = re.compile(r"@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@")


class PatchError(Exception):
    pass


def apply_patch(base: list[str], patch: str) -> list[str]:
    lines = patch.splitlines(keepends=True)
    index = 0
    while index < len(lines) and not lines[index].startswith("@@"):
        index += 1
    if index == len(lines):
        raise PatchError("the patch carries no hunk")
    result: list[str] = []
    position = 0
    while index < len(lines):
        match = HUNK.match(lines[index])
        if match is None:
            raise PatchError(f"malformed hunk header at line {index + 1}")
        old_start = int(match.group(1))
        old_count = int(match.group(2)) if match.group(2) is not None else 1
        new_count = int(match.group(4)) if match.group(4) is not None else 1
        start = old_start - 1 if old_count else old_start
        if start < position or start > len(base):
            raise PatchError(f"hunk at line {index + 1} is out of order")
        result.extend(base[position:start])
        position = start
        index += 1
        removed = added = 0
        while index < len(lines) and not lines[index].startswith("@@"):
            line = lines[index]
            tag, body = line[:1], line[1:]
            if tag == " " or tag == "-":
                if position >= len(base) or base[position] != body:
                    raise PatchError(f"context mismatch at base line {position + 1}")
                position += 1
                removed += 1
                if tag == " ":
                    result.append(body)
                    added += 1
            elif tag == "+":
                result.append(body)
                added += 1
            else:
                raise PatchError(f"unexpected patch line {index + 1}")
            index += 1
        if removed != old_count or added != new_count:
            raise PatchError(f"hunk ending before line {index + 1} does not match its header counts")
    result.extend(base[position:])
    return result


def main(source_dir: str, module_dir: str, out_dir: str, pristine_out: str) -> int:
    source = Path(source_dir)
    module = Path(module_dir)
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    manifest = json.loads((source / "manifest.json").read_text())
    kube = module / "internal" / "kube"
    base_bytes = (kube / "client.go").read_bytes()
    recorded_base = manifest["base_sha256"]
    if hashlib.sha256(base_bytes).hexdigest() != recorded_base:
        print("the pristine client source does not match the recorded digest", file=sys.stderr)
        return 1
    base = base_bytes.decode().splitlines(keepends=True)
    for candidate in manifest["candidates"]:
        name = candidate["patch"]
        if name is None:
            text = "".join(base)
        else:
            try:
                text = "".join(apply_patch(base, (source / name).read_text()))
            except PatchError as error:
                print(f"{candidate['id']}: {error}", file=sys.stderr)
                return 1
        expected = candidate["sha256"]
        if hashlib.sha256(text.encode()).hexdigest() != expected:
            print(f"{candidate['id']}: the applied result does not match its digest", file=sys.stderr)
            return 1
        (out / f"{candidate['id']}.go").write_text(text)
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2, sort_keys=True) + "\n")
    pristine = {
        path.relative_to(kube).as_posix(): hashlib.sha256(path.read_bytes()).hexdigest()
        for path in sorted(kube.rglob("*"))
        if path.is_file() and not path.is_symlink()
    }
    Path(pristine_out).write_text(json.dumps(pristine, indent=2, sort_keys=True) + "\n")
    print(f"applied {len(manifest['candidates'])} candidates; {len(pristine)} pristine files recorded")
    return 0


if __name__ == "__main__":
    sys.exit(main(*sys.argv[1:5]))
