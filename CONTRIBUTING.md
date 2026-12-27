# Contributing

Thanks for taking the time. ferry is a personal project (see the README):
issues and pull requests are read on a best-effort basis, with no promise of
an answer, a fix or a merge.

## How this repository works

ferry is developed in a private Forgejo instance and push-mirrored here, so
GitHub shows what was pushed there. Issues and pull requests opened on GitHub
are read here, when there is time; nothing carries them over automatically.

## Issues

Open an issue for bugs, questions and ideas. Please include the version, the
SMB server you use (software and version, not its address), what you
expected, what happened, and the relevant output — with user names, host
names and paths removed where they are private. ferry never logs passwords;
if you ever see one in its output, that is a security problem: see
[SECURITY.md](SECURITY.md).

## Pull requests

- Target **`develop`**. Pull requests against other branches are not picked up.
- Use [Conventional Commits](https://www.conventionalcommits.org/): `feat:` and
  `fix:` make a release, `chore:`, `ci:`, `docs:` and `build:` do not.
  Versions and the changelog are derived from them.
- Run the checks before pushing (`task ci`, and the interface's
  `task ui-lint ui-i18n ui-test ui-build`): the README's *Quick start* has
  the commands. They need [task](https://taskfile.dev).
- Explain the why in the commit body when the diff does not.
- Keep to the ground rules in [CLAUDE.md](CLAUDE.md) — above all: Samba
  decides every access, nothing is persisted but the optional cache of
  derived data, and credentials never reach a
  log, trace, metric or error.
- Use fictional data in tests, examples and screenshots (`alex`,
  `nas.example.lan`), never a real server or person.
- If you change CI configuration (`.forgejo/`, `.github/`), say why in the
  description. Such pull requests are read with particular care before any
  workflow of theirs runs.

### What happens after you open one

If a change is taken, it is applied in the Forgejo repository, with your
authorship kept, and arrives here with the next push; the pull request is then
closed with a note. GitHub's own CI does not run on pull requests.
