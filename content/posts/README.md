# essays directory

This directory contains longer essays in Markdown format.

## Structure

Organize essays by year/month for better scalability:

```
content/posts/
  ├── 2024/
  │   ├── 01/
  │   │   ├── my-first-essay.md
  │   │   └── another-essay.md
  │   └── 02/
  │       └── february-essay.md
  └── 2025/
      └── 01/
          └── new-year-essay.md
```

Or organize by category:

```
content/posts/
  ├── tech/
  │   ├── essay-1.md
  │   └── essay-2.md
  ├── life/
  │   └── essay-3.md
  └── music/
      └── essay-4.md
```

## Markdown Format

Each essay should have frontmatter at the top:

```markdown
---
title: "My Essay Title"
category: tech
date: 2024-01-15
slug: my-essay-title
draft: false
edition: "v1.0"
---

Your markdown content here...
```

### Frontmatter Fields

- `title` (required): Essay title
- `category` (optional): One of: tech, life, music, games, movies, tv, books (default: life)
- `date` (optional): Publication date (ISO format or YYYY-MM-DD)
- `slug` (optional): URL slug (auto-generated from title if not provided)
- `draft` (optional): Set to `true` for draft essays
- `edition` (optional): Edition/version string

## Margin notes and related memories

Use ordinary Markdown footnotes for short author asides:

```markdown
The sentence the note belongs to.[^aside]

[^aside]: A small aside, in the author's voice.
```

They remain normal footnotes without JavaScript. On wide screens they appear in
the right margin; on phones and in quiet view they become inline disclosures.
Keep important story details in the main text.

A manually chosen closing section connects existing entries:

```markdown
## Related memories

- [Another essay](/essays/another-essay/) — why it belongs here.
```

Use only genuine connections, verify destinations, and omit the section when
nothing fits. Local links are adjusted for subdirectory builds. Keep footnote
definitions after the closing section in the source.
