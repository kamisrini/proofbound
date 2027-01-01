"""Runs a command in a terminal of its own and types the answers, one at each question (P18 demo).

    python3 typist.py <answer>... -- <command>...

It waits for a line that ends with a space and then falls quiet, which is how proofbound asks. It fails when
an answer is left over, when a question has none, or when the command fails.
"""
import os
import pty
import select
import sys
import time

cut = sys.argv.index("--")
answers, command = sys.argv[1:cut], sys.argv[cut + 1:]
pid, fd = pty.fork()
if pid == 0:
    os.execvp(command[0], command)
seen, deadline = b"", time.time() + 90
while time.time() < deadline:
    ready, _, _ = select.select([fd], [], [], 0.3)
    if ready:
        try:
            got = os.read(fd, 65536)
        except OSError:
            break
        if not got:
            break
        sys.stdout.buffer.write(got.replace(b"\r\n", b"\n"))
        sys.stdout.buffer.flush()
        seen += got
    elif seen.endswith(b" "):
        if not answers:
            sys.exit("typist: a question with no answer")
        os.write(fd, answers.pop(0).encode() + b"\n")
        seen = b""
else:
    sys.exit("typist: no end after 90 seconds")
code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
if code == 0 and answers:
    sys.exit("typist: nobody asked for: " + ", ".join(answers))
sys.exit(code)
