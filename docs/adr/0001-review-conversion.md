# 1. Sanitize reviews, then convert them to CommonMark

## Status

Proposed, 2026-12-27.

## Context

Old reviews are HTML and `music-central` stores Markdown. The converter, `html-to-markdown`, does not sanitize its input. In tests it also left text that looks like an entity, such as a literal `&copy;`, unescaped, so Markdown would show it as ©.

## Decision

In `internal/markdown`:

- `bluemonday` removes scripts, styles, event handlers and unsafe links first
- `html-to-markdown` then converts to CommonMark, without its table and strikethrough extensions
- text that looks like an entity is escaped before conversion

## Consequences

- Underline and strikethrough are lost, but their text is kept. Table cells become separate paragraphs.
- Line breaks in the HTML source are not kept, because HTML does not show them.
- Links and images are kept, including relative ones, which will no longer work.
