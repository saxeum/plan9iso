# goal: count_lines
# The agent is given ONLY the goal text. It must author bash that achieves it.
# The harness then translates that bash through posixrc and runs the rc on the
# guest, checking the goal is actually met -- authorship is verified, never
# trusted.
goal_text: Read the file names.txt in the current directory. Write to count.txt a
  single line of the form exactly "count=N" where N is the number of lines in
  names.txt. Then print the contents of count.txt to stdout.
seed: names.txt: ada
  grace
  linus
check_file: count.txt
check_expect: count=3
