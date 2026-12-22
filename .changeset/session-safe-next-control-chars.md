---
"@fe-platform/session": patch
---

`safeNext` returns `/` for a path that contains a control character, because a browser strips tabs and line breaks and would read `/<tab>/host` as another origin.
