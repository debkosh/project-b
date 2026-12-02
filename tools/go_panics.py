"""Go panics in an app's output, which every real-app driver fails a run on: a nil pointer at
quit sat in gate-sy's log while every check passed (2026-12-02)."""

# The one Go panic a run asks for: check_basics' Go crash area panics over DevTools.
ASKED = ("panic: ProjectB.panic, asked for over DevTools",)


def go_panics(lines):
    """Each Go panic or fatal error in lines, an app's output, with the stack under it. Go
    writes them at the start of a line, "panic: " or "fatal error: "; Chromium's own FATAL
    lines start with a bracket and aren't Go's."""
    lines = list(lines)
    return ["\n".join(lines[i:i + 40]) for i, line in enumerate(lines)
            if line.startswith(("panic: ", "fatal error: ")) and line not in ASKED]
