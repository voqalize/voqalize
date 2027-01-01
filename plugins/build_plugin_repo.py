#!/usr/bin/env python3
"""Build the tree of the public repo voqalize/plugin from this monorepo.

    python3 plugins/build_plugin_repo.py <monorepo checkout> <output dir>

voqalize/plugin is generated, never edited by hand: `plugins/voqalize/` here is
the source of truth, and .github/workflows/sync-plugin-repo.yml runs this script
and commits its output there (`prod` -> its `main`, `main` -> its `dev`). The
repo's root is the plugin, its own Claude Code marketplace and its own Gemini CLI
extension:

    .claude-plugin/plugin.json        plugins/voqalize's, "repository" pointed at the new repo
    .claude-plugin/marketplace.json   generated: marketplace "voqalize", one plugin, source "./"
    .claude-plugin/icon.png
    .cursor-plugin/plugin.json        plugins/voqalize's, as is
    gemini-extension.json             the monorepo root's, as is
    skills/**                         plugins/voqalize/skills, symlinks resolved to files
    README.md                         plugins/voqalize/README.md
    LICENSE                           the monorepo root's (Apache-2.0)

Nothing else. The output is deterministic: the same checkout gives the same bytes,
so the workflow commits only when the plugin really changed. Anything missing or
unexpected in the source stops the build with an error rather than shipping a
plugin with a hole in it. Python 3.12 standard library only: CI runs it on the
runner's own python3, with nothing installed.
"""

from __future__ import annotations

import json
import re
import shutil
import sys
from pathlib import Path
from typing import Any

REPO_URL = "https://github.com/voqalize/plugin"
PLUGIN_NAME = "voqalize"
MARKETPLACE_SCHEMA = "https://code.claude.com/schemas/marketplace.json"
OWNER = {"name": "Voqalize", "url": "https://voqalize.com"}

# What plugins/voqalize may hold, relative to it. A new top-level entry fails the
# build: decide where it goes in the public repo (and in this list) first.
SOURCE_FILES = (
    ".claude-plugin/plugin.json",
    ".claude-plugin/icon.png",
    ".cursor-plugin/plugin.json",
    "README.md",
    "LICENSE",
)
SOURCE_TOP_LEVEL = frozenset({".claude-plugin", ".cursor-plugin", "skills", "README.md", "LICENSE"})
# Local clutter that never reaches git; skipped rather than shipped.
IGNORED_NAMES = frozenset({"__pycache__", ".DS_Store"})

# A markdown link or image target: [text](target) / ![alt](target).
_LINK = re.compile(r"!?\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+\"[^\"]*\")?\s*\)")


class BuildError(Exception):
    pass


def _read_json(path: Path) -> dict[str, Any]:
    if not path.is_file():
        raise BuildError(f"missing required file: {path}")
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as e:
        raise BuildError(f"{path} is not valid JSON: {e}") from e
    if not isinstance(data, dict):
        raise BuildError(f"{path} must hold a JSON object")
    return data  # pyright: ignore[reportUnknownVariableType]


def _write_json(path: Path, data: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def _copy_file(src: Path, dst: Path) -> None:
    if not src.exists():  # follows symlinks: a dangling link lands here
        raise BuildError(f"missing required file (or dangling symlink): {src}")
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy(src, dst)  # content and mode, following symlinks


def _copy_tree(src: Path, dst: Path) -> None:
    """Copy src to dst with every symlink replaced by what it points at."""
    if not src.is_dir():
        raise BuildError(f"missing required directory (or dangling symlink): {src}")
    for child in sorted(src.iterdir()):
        if child.name in IGNORED_NAMES:
            continue
        if child.is_dir():  # follows a symlink to a directory
            _copy_tree(child, dst / child.name)
        else:
            _copy_file(child, dst / child.name)


def _mcp_urls(manifest: dict[str, Any]) -> dict[str, str]:
    servers = manifest.get("mcpServers")
    if not isinstance(servers, dict) or not servers:
        return {}
    return {
        str(name): str(cfg.get("url"))  # pyright: ignore[reportUnknownMemberType]
        for name, cfg in servers.items()  # pyright: ignore[reportUnknownVariableType]
        if isinstance(cfg, dict)
    }


def _check_readme_links(out: Path) -> None:
    """Every relative link in the README must resolve inside the generated repo."""
    readme = out / "README.md"
    for target in _LINK.findall(readme.read_text(encoding="utf-8")):
        if re.match(r"^[a-z][a-z0-9+.-]*:", target, re.IGNORECASE) or target.startswith("#"):
            continue  # absolute URL, mailto:, or an anchor in the same page
        path = target.split("#", 1)[0].split("?", 1)[0]
        resolved = (out / path).resolve()
        if not resolved.is_relative_to(out.resolve()) or not resolved.exists():
            raise BuildError(
                f"README.md links to {target!r}, which does not exist at the root of "
                f"voqalize/plugin; link it absolutely or ship the file"
            )


def build(monorepo: Path, out: Path) -> None:
    source = monorepo / "plugins" / PLUGIN_NAME
    if not source.is_dir():
        raise BuildError(f"{source} is not a directory; is {monorepo} the monorepo checkout?")
    if out.exists() and (not out.is_dir() or any(out.iterdir())):
        raise BuildError(f"output {out} must be an empty directory or not exist yet")

    unexpected = sorted(
        p.name for p in source.iterdir() if p.name not in SOURCE_TOP_LEVEL | IGNORED_NAMES
    )
    if unexpected:
        raise BuildError(
            f"{source} holds {unexpected}, which the voqalize/plugin layout has no place "
            f"for; add it to plugins/build_plugin_repo.py deliberately"
        )
    for rel in SOURCE_FILES:
        if not (source / rel).is_file():
            raise BuildError(f"missing required file: {source / rel}")

    license_src = monorepo / "LICENSE"
    if not license_src.is_file():
        raise BuildError(f"missing required file: {license_src}")
    if (source / "LICENSE").read_bytes() != license_src.read_bytes():
        raise BuildError(f"{source / 'LICENSE'} differs from {license_src}; make them the same")

    plugin = _read_json(source / ".claude-plugin" / "plugin.json")
    if plugin.get("name") != PLUGIN_NAME:
        raise BuildError(f"plugin.json name is {plugin.get('name')!r}, expected {PLUGIN_NAME!r}")
    description = plugin.get("description")
    if not isinstance(description, str) or not description:
        raise BuildError("plugin.json has no description")

    gemini = _read_json(monorepo / "gemini-extension.json")
    for key in ("name", "description", "mcpServers"):
        if key not in gemini:
            raise BuildError(f"{monorepo / 'gemini-extension.json'} has no {key!r}")
    if gemini["name"] != PLUGIN_NAME:
        raise BuildError(f"gemini-extension.json name is {gemini['name']!r}, expected voqalize")
    if _mcp_urls(gemini) != _mcp_urls(plugin):
        raise BuildError(
            "gemini-extension.json and plugins/voqalize/.claude-plugin/plugin.json name "
            f"different MCP servers: {_mcp_urls(gemini)} vs {_mcp_urls(plugin)}"
        )

    # Copy first, then (re)write the generated files over the copies.
    out.mkdir(parents=True, exist_ok=True)
    for rel in SOURCE_FILES:
        if rel != "LICENSE":
            _copy_file(source / rel, out / rel)
    _copy_file(license_src, out / "LICENSE")
    _copy_tree(source / "skills", out / "skills")
    if not any((out / "skills").glob("*/SKILL.md")):
        raise BuildError(f"{source / 'skills'} has no <name>/SKILL.md")

    plugin["repository"] = REPO_URL
    _write_json(out / ".claude-plugin" / "plugin.json", plugin)

    # Cloudflare's cloudflare/skills ships this shape: plugin.json and
    # marketplace.json side by side in the root's .claude-plugin/, plugin source "./".
    _write_json(
        out / ".claude-plugin" / "marketplace.json",
        {
            "$schema": MARKETPLACE_SCHEMA,
            "name": PLUGIN_NAME,
            "description": "The Voqalize plugin for coding agents.",
            "owner": OWNER,
            "plugins": [{"name": PLUGIN_NAME, "source": "./", "description": description}],
        },
    )

    _write_json(out / "gemini-extension.json", gemini)

    _check_readme_links(out)


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print(f"usage: {argv[0]} <monorepo checkout> <output dir>", file=sys.stderr)
        return 2
    try:
        build(Path(argv[1]), Path(argv[2]))
    except BuildError as e:
        print(f"build_plugin_repo: error: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
