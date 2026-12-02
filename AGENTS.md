## Commits

Use the Angular commit format (`feat:`, `fix:`, `docs:`, `chore:`, `ci:`, `refactor:`, `test:`; `BREAKING CHANGE:` footer for majors). CI derives release versions from it, so a wrong type ships the wrong version.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on derekslenk/nightglass (via `gh`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default vocabulary: bug, enhancement, needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` + `docs/adr/`. See `docs/agents/domain.md`.

### External peers

Mode `auto`: hardened Claude or Codex adapter, default model, effort high. See `docs/agents/cross-model.json`.
