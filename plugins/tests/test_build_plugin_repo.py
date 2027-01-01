"""plugins/build_plugin_repo.py writes exactly the voqalize/plugin layout.

Runs under pytest (`uv run pytest plugins/tests`) and, with nothing installed, as
`python3 plugins/tests/test_build_plugin_repo.py`, which is how
.github/workflows/sync-plugin-repo.yml runs it before every sync.
"""

from __future__ import annotations

import hashlib
import json
import shutil
import sys
import tempfile
from collections.abc import Callable
from pathlib import Path

PLUGINS = Path(__file__).resolve().parents[1]
MONOREPO = PLUGINS.parent
sys.path.insert(0, str(PLUGINS))

import build_plugin_repo  # noqa: E402

TOP_LEVEL = {
    ".claude-plugin",
    ".cursor-plugin",
    "gemini-extension.json",
    "skills",
    "README.md",
    "LICENSE",
}
FIXED_FILES = {
    ".claude-plugin/plugin.json",
    ".claude-plugin/marketplace.json",
    ".claude-plugin/icon.png",
    ".cursor-plugin/plugin.json",
    "gemini-extension.json",
    "README.md",
    "LICENSE",
}


def _files(root: Path) -> dict[str, str]:
    return {
        p.relative_to(root).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
        for p in sorted(root.rglob("*"))
        if p.is_file()
    }


def _load(path: Path) -> dict[str, object]:
    return json.loads(path.read_text(encoding="utf-8"))


def _fake_monorepo(tmp_path: Path) -> Path:
    """A copy of the inputs the build reads, safe to break."""
    repo = tmp_path / "repo"
    shutil.copytree(PLUGINS / "voqalize", repo / "plugins" / "voqalize", symlinks=True)
    shutil.copy(MONOREPO / "LICENSE", repo / "LICENSE")
    shutil.copy(MONOREPO / "gemini-extension.json", repo / "gemini-extension.json")
    return repo


def test_layout(tmp_path: Path) -> None:
    out = tmp_path / "out"
    build_plugin_repo.build(MONOREPO, out)

    assert {p.name for p in out.iterdir()} == TOP_LEVEL
    files = _files(out)
    extra = {f for f in files if f not in FIXED_FILES and not f.startswith("skills/")}
    assert not extra, extra
    assert files.keys() >= FIXED_FILES
    assert {p.name for p in (out / ".claude-plugin").iterdir()} == {
        "plugin.json",
        "marketplace.json",
        "icon.png",
    }
    assert {p.name for p in (out / ".cursor-plugin").iterdir()} == {"plugin.json"}
    assert not [p for p in out.rglob("*") if p.is_symlink()]

    # Every skill in the source, byte for byte.
    src_skills = _files(PLUGINS / "voqalize" / "skills")
    out_skills = {k.removeprefix("skills/"): v for k, v in files.items() if k.startswith("skills/")}
    assert out_skills == src_skills
    assert (out / "skills" / "build-voice-agent" / "SKILL.md").is_file()
    assert (out / "LICENSE").read_bytes() == (MONOREPO / "LICENSE").read_bytes()
    assert (out / "README.md").read_bytes() == (PLUGINS / "voqalize" / "README.md").read_bytes()


def test_manifests(tmp_path: Path) -> None:
    out = tmp_path / "out"
    build_plugin_repo.build(MONOREPO, out)
    src_plugin = _load(PLUGINS / "voqalize" / ".claude-plugin" / "plugin.json")

    plugin = _load(out / ".claude-plugin" / "plugin.json")
    assert plugin["repository"] == "https://github.com/voqalize/plugin"
    assert {k: v for k, v in plugin.items() if k != "repository"} == {
        k: v for k, v in src_plugin.items() if k != "repository"
    }
    assert list(plugin) == list(src_plugin)  # key order kept

    assert _load(out / "gemini-extension.json") == _load(MONOREPO / "gemini-extension.json")

    market = _load(out / ".claude-plugin" / "marketplace.json")
    assert market["name"] == "voqalize"
    assert market["owner"] == {"name": "Voqalize", "url": "https://voqalize.com"}
    assert market["plugins"] == [
        {"name": "voqalize", "source": "./", "description": src_plugin["description"]}
    ]


def test_deterministic(tmp_path: Path) -> None:
    build_plugin_repo.build(MONOREPO, tmp_path / "a")
    build_plugin_repo.build(MONOREPO, tmp_path / "b")
    assert _files(tmp_path / "a") == _files(tmp_path / "b")


def test_symlinks_resolved(tmp_path: Path) -> None:
    repo = _fake_monorepo(tmp_path)
    skills = repo / "plugins" / "voqalize" / "skills"
    (skills / "linked").symlink_to(skills / "stage-move", target_is_directory=True)
    (skills / "stage-move" / "ALIAS.md").symlink_to("SKILL.md")
    out = tmp_path / "out"
    build_plugin_repo.build(repo, out)
    assert not [p for p in out.rglob("*") if p.is_symlink()]
    body = (skills / "stage-move" / "SKILL.md").read_bytes()
    assert (out / "skills" / "linked" / "SKILL.md").read_bytes() == body
    assert (out / "skills" / "stage-move" / "ALIAS.md").read_bytes() == body


def _expect_error(repo: Path, out: Path, fragment: str) -> None:
    try:
        build_plugin_repo.build(repo, out)
    except build_plugin_repo.BuildError as e:
        assert fragment in str(e), str(e)
    else:
        raise AssertionError(f"build succeeded; expected an error about {fragment!r}")


def test_fails_loudly(tmp_path: Path) -> None:
    cases: list[tuple[str, Callable[[Path], None], str]] = [
        ("icon", lambda r: (r / "plugins/voqalize/.claude-plugin/icon.png").unlink(), "icon.png"),
        ("readme", lambda r: (r / "plugins/voqalize/README.md").unlink(), "README.md"),
        ("gemini", lambda r: (r / "gemini-extension.json").unlink(), "gemini-extension.json"),
        ("license", lambda r: (r / "LICENSE").write_text("other\n"), "LICENSE"),
        ("stray", lambda r: (r / "plugins/voqalize/notes.txt").write_text("x"), "notes.txt"),
        (
            "dangling",
            lambda r: (r / "plugins/voqalize/skills/gone.md").symlink_to("nowhere.md"),
            "dangling",
        ),
        (
            "readme-link",
            lambda r: (r / "plugins/voqalize/README.md").write_text("[x](../docs/a.md)\n"),
            "../docs/a.md",
        ),
        (
            "mcp-drift",
            lambda r: (r / "gemini-extension.json").write_text(
                json.dumps({"name": "voqalize", "description": "d", "mcpServers": {}})
            ),
            "MCP servers",
        ),
    ]
    for name, breakage, fragment in cases:
        repo = _fake_monorepo(tmp_path / name)
        breakage(repo)
        _expect_error(repo, tmp_path / name / "out", fragment)


def test_refuses_non_empty_output(tmp_path: Path) -> None:
    out = tmp_path / "out"
    out.mkdir()
    (out / "old.txt").write_text("x")
    _expect_error(MONOREPO, out, "empty directory")


if __name__ == "__main__":
    tests = [(n, f) for n, f in sorted(globals().items()) if n.startswith("test_") and callable(f)]
    for name, fn in tests:
        with tempfile.TemporaryDirectory() as tmp:
            fn(Path(tmp))
        print(f"ok  {name}")
    print(f"{len(tests)} passed")
