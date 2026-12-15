# 07_verify_or_fix -- verify a generated file against a golden, and if it
# differs, regenerate it.  Structure: a || fallback recovered from an if/else,
# tee to keep a copy while piping, sort/tr normalisation, and cmp for the check.
mkdir -p /tmp/pr07
echo 'b 2' > /tmp/pr07/items.txt
echo 'a 3' >> /tmp/pr07/items.txt
echo 'c 1' >> /tmp/pr07/items.txt
sort /tmp/pr07/items.txt | tr a-z A-Z | tee /tmp/pr07/sorted.txt
sort /tmp/pr07/items.txt | tr a-z A-Z > /tmp/pr07/golden.txt
cmp -s /tmp/pr07/sorted.txt /tmp/pr07/golden.txt && echo "match" > /tmp/pr07/verdict.txt || echo "differ" > /tmp/pr07/verdict.txt
cat /tmp/pr07/verdict.txt
echo "count=$(sort /tmp/pr07/items.txt | awk 'END{print NR}')" > /tmp/pr07/line1.txt
### BASH: c=$(sort /tmp/pr07/items.txt | awk 'END{print NR}'); echo "count=$c" > /tmp/pr07/line1.txt
cat /tmp/pr07/line1.txt
