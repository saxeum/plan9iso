# goal: grep_count
goal_text: The file log.txt holds log lines. Count how many lines contain the
  word ERROR (case-sensitive) and write the number to errors.txt as exactly
  "errors=C". Print the count to stdout.
seed: log.txt: INFO start
  ERROR disk full
  WARN retry
  ERROR timeout
  INFO done
check_file: errors.txt
check_expect: errors=2
