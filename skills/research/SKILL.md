---
name: research
description: Investigate a question against high-trust primary sources and attach cited findings to a keel issue comment with sources[]. Use when the user wants a topic researched, docs or API facts gathered, or reading legwork delegated to a background agent.
---

Spin up a **background agent** to do the research, so you keep working while it reads. Start it with a fresh context window. Never write standalone research Markdown files in the repository; attach findings directly to `keel`.

Its job:

1. Investigate the question against **primary sources** (official docs, source code, specs, first-party APIs), not secondary write-ups. Follow every claim back to the source that owns it.
2. Format a concise, cited summary of the findings with an explicit `sources[]` list of primary URLs or file/commit references.
3. Attach the findings to the target `keel` issue as a comment (`keel update <id> --comment "<findings>"` — or create a new `keel` issue with `keel new --type issue --title "Research: <topic>"` if no target issue exists yet) and report the issue ID back to the user.
