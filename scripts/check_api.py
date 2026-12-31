"""Compare SMTP2GO's public OpenAPI contract without accessing a mail account."""

import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

BASELINE = Path(__file__).with_name("smtp2go.json")
DOCS = "https://developers.smtp2go.com/reference/general-api-resources"
IGNORE = {"description", "title", "summary", "example", "examples", "x-examples",
          "x-readme", "externalDocs", "tags", "operationId"}


def fetch(url):
    return subprocess.check_output([
        "curl", "--disable", "-fsS", "--proto", "=https", "--max-time", "30",
        "--retry", "3", "--retry-all-errors", "--max-filesize", "5000000", url,
    ], text=True)


def upstream():
    # ReadMe assigns a new registry ID when the publisher replaces the API file.
    ids = set(re.findall(r'"apiRegistries":\[\{"filename":"schema\.json","uuid":"([a-zA-Z0-9_-]+)"\}\]', fetch(DOCS)))
    if len(ids) != 1:
        raise ValueError("Could not identify a unique public SMTP2GO schema")
    return json.loads(fetch("https://dash.readme.com/api/v1/api-registry/" + ids.pop()))


def contract(value, field=None):
    if isinstance(value, dict):
        # A payload field can itself be named 'description' or 'title'.
        return {k: contract(v, None if field in ("properties", "schemas") else k)
                for k, v in value.items()
                if field in ("properties", "schemas") or k not in IGNORE}
    if isinstance(value, list):
        items = [contract(v) for v in value]
        return sorted(items) if field in ("enum", "required") and all(isinstance(i, str) for i in items) else items
    return value


def digest(value):
    return "sha256:" + hashlib.sha256(json.dumps(value, sort_keys=True).encode()).hexdigest()


def snapshot(spec):
    paths = spec["paths"]
    if not spec["openapi"].startswith("3.") or not paths or not isinstance(paths, dict):
        raise ValueError("Invalid OpenAPI document")
    result = {"shared": digest(contract({k: spec[k] for k in ("components", "security", "servers")}))}
    for path, operations in paths.items():
        if not re.fullmatch(r"/[a-zA-Z0-9_/{}.-]{1,150}", path) or not isinstance(operations, dict):
            raise ValueError("Unexpected API path or operation")
        result[path] = digest(contract(operations))
    return result


def changes(before, after):
    lines = []
    for path in sorted(before.keys() | after.keys()):
        if before.get(path) == after.get(path):
            continue
        kind = "Added" if path not in before else "Removed" if path not in after else "Changed"
        lines.append(f"- {kind} `{path}`")
    return lines


if __name__ == "__main__":
    current = snapshot(upstream())
    if sys.argv[1:] == ["--refresh"]:
        BASELINE.write_text(json.dumps(current, indent=2, sort_keys=True) + "\n")
    else:
        baseline = json.loads(BASELINE.read_text())
        diff = changes(baseline, current)
        if diff:
            print("\n".join(diff))
            print("<!-- smtp2go-drift-" + digest([baseline, current]).split(":")[1] + " -->")
