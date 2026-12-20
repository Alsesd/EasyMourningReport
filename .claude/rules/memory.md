# Memory

The memory lives IN THE REPOSITORY: `.claude/memory/` (index `MEMORY.md`). Cloud containers are ephemeral, so never keep
memory only under `~/.claude`. Read and edit the files there and commit them with the work they describe.

On a local machine the structured-memory skill's path `~/.claude/projects/<project-path>/memory/` is a symlink to
this folder (`ln -s "$PWD/.claude/memory" ~/.claude/projects/-home-...-EasyMourningReport/memory`), so the harness
auto-memory and the skill write here too. Never replace the link with a real folder or move files out of the repo.

## Recall — Before Responding

Check memory when the message involves past decisions, preferences, system
knowledge, or prior work. Skip when the topic is already fully in context.

To recall: read the MEMORY.md index, scan descriptions for relevance, load
matching memory files. Don't load everything — be selective.

## Remember — After Responding

Run this decision tree after every substantive response:

1. **Does this exchange contain a user directive, reasoning conclusion, or
   durable fact?** If no to all, stop.
2. **Does an overlapping memory exist?** If yes, update it. If it contradicts,
   replace it. If no overlap, create a new file.
3. **Is it worth storing?** Multi-source synthesis or user-specific context
   that can't be recovered by search? Yes, save. Single-query public fact? Skip.

## Memory File Format

Save each memory as its own file in `.claude/memory/`:

```markdown
---
name: descriptive-name
description: one-line summary for relevance matching
type: user | feedback | project | reference
---

Content here. For feedback/project types, include:
**Why:** reason behind it
**How to apply:** when this matters
```

## What NOT to Save

- Code patterns derivable from reading the codebase
- Git history (use git log)
- Debugging solutions (the fix is in the code)
- Ephemeral task details for the current session only
- Secrets, API keys, or tokens

## Index Maintenance

After creating or updating a memory file, add or update its entry in MEMORY.md.
Keep the index concise — one line per entry with a brief description.
