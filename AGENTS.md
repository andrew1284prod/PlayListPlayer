# PlaylistPlayer agent notes

## Build naming

This project uses build numbers, not semantic versions. There are no dotted versions such as `9.0`, `9.0.0`, or `build 9.0`.

- Main builds are named `build <N>`: `build 9`, `build 10`, and so on.
- Hotfixes append `HotFix`: `build 9 HotFix`, `build 10 HotFix`.
- Short form for hotfixes: `b9-HF`, `b10-HF`.
- In new docs, UI strings, commits, tags, and release names, use this scheme instead of dotted versions. Legacy dotted strings that still exist in the repo are out of date and should not be copied into new work.
