# Voqalize plugin

Build Voqalize voice agents from your coding agent. The plugin adds nine skills
and works with the Voqalize connector in the Claude directory.

- `build-voice-agent` builds a voice agent from your codebase through the Voqalize
  connector's `start_build_from_code` steps.
- `voice-agent-design`, `voice-sales` and `voice-website-guide` are playbooks:
  what to ask, how to design the agent, what to avoid.
- `stage-author`, `stage-debug`, `stage-explorer`, `stage-move` and
  `stage-review` add Stage to your web app, so the agent can show and do things
  on screen while it talks.

The Voqalize connector asks you to sign in when you connect it.

In Claude Code, from the `prod` branch (the released plugin; `main` is
development):

```
/plugin marketplace add voqalize/voqalize#prod
/plugin install voqalize@voqalize
```

Install commands for every other coding agent are in the
[repository README](https://github.com/voqalize/voqalize#use-voqalize-from-your-coding-agent).
Documentation: [docs.voqalize.com](https://docs.voqalize.com).

## Install the SDK

The plugin does not install anything. Your brain uses the Python SDK
`voqalize-agent-sdk`, and your web page uses `@voqalize/client-transport` (and
`@voqalize/stage` if you add Stage). Install them yourself, at these exact
versions and checksums.

Python: save this as `requirements-voqalize.txt`. Each `--hash` is the PyPI
SHA-256 of one file of 0.18.0 (the wheel, then the source archive).

```
voqalize-agent-sdk==0.18.0 \
    --hash=sha256:74d521669491e1c0e613239f8d14615ae9c853beb2ee8ab564a17872c6142b6e \
    --hash=sha256:1853eca9d4ae28c13da9458c1ead609a4f5c66474ca6ea0c2776710fcb3e0720
```

Then install it in two steps, with pip or with uv. The first installs only the
SDK's own file, checked against those hashes; `--no-deps` keeps hash-checking
mode from asking for a hash for every dependency:

```sh
pip install --no-deps --require-hashes -r requirements-voqalize.txt
uv pip install --no-deps --require-hashes -r requirements-voqalize.txt
```

The second installs the SDK's dependencies. The SDK itself is already installed
at 0.18.0, so it is not fetched again:

```sh
pip install voqalize-agent-sdk==0.18.0
uv pip install voqalize-agent-sdk==0.18.0
```

The hashes pin the SDK only. Its dependencies are resolved from its own version
ranges when you install, not fixed here; pin them in your own lock file if you
need them fixed too.

Browser:

```sh
npm install --save-exact @voqalize/client-transport@0.6.0 @voqalize/stage@0.2.0
```

Your lockfile must then show these `integrity` values:

| Package | Integrity (sha512) |
|---|---|
| `@voqalize/client-transport@0.6.0` | `sha512-zH7L4JGh1TULPu4+Uc5Jyfj7LNDjPOg5X2GKRfd0Tm3iUawzCgya+Q+ZsQd9HUroyFErP3oOzLFh6HEMTYMn0w==` |
| `@voqalize/stage@0.2.0` | `sha512-J9h6Hw7Xl85X2HmhQ2kWFU8qbpvyNMPufQdLblRlLPlw++IaEX7q597l8ADYbtLHZFNmLVA4Jo3YOCdvZyDifg==` |

To check against the registry, run `npm view @voqalize/client-transport@0.6.0 dist.integrity`
and `npm view @voqalize/stage@0.2.0 dist.integrity`. Their dependencies are
resolved when you install.

Licensed under the [Apache License 2.0](LICENSE).
