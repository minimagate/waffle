# Debugging

No fix before the cause.

1. Read the whole error and stack trace; start at the top frame in our code.
2. Reproduce with the smallest failing input. If you cannot, gather data instead of guessing.
3. Find where it goes wrong: `git log` or `git bisect` for what changed, a value logged at each boundary, a similar path that works. Follow the bad value back to where it was made.
4. Write one hypothesis, "X causes it because Y", and change one thing to test it. Wrong: undo it and form a new one.
5. Fix at the source with a non-visual regression test seen failing first, then check the other callers.

Two failed fixes mean the picture is wrong: back to step 1. After a third, question the design with the user.
