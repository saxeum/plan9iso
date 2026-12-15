# 12_nested_capture -- TIER B: command substitution nested 2+ deep, result then
# pattern-matched.  bash `$( )` is one string; rc `` `{ } `` is a *list*.  Nested
# captures translate to nested backquotes (right fiber), but a plan that assumes
# the innermost value is a single string, then splits or matches it, is where
# the base can bite.
#
# Pattern matching uses case/tests rather than `[ ... ]` on the captured value,
# and the final check greps the assembled output.
mkdir -p /tmp/pr12
echo alpha > /tmp/pr12/a.txt
echo beta > /tmp/pr12/b.txt
inner=$(echo $(echo alpha))
echo "inner=$inner"
outer=$(echo $(cat $(echo /tmp/pr12/a.txt)))
echo "outer=$outer"
nested=$(echo $(echo $(echo gamma) $(echo delta)))
echo "nested=$nested"
inner=$(echo $(echo alpha))
echo "$inner" > /tmp/pr12/got.txt
grep -c alpha /tmp/pr12/got.txt > /tmp/pr12/m.txt
n=$(cat /tmp/pr12/m.txt)
echo "matched=$n"
words=$(echo one two three)
echo "words=$words"
wc=$(echo $(echo one two three) | wc -w)
echo "wc=$wc"
### DIVERGE: bash `words=$(...)` is one string "one two three"; rc `` words=`{...} `` is the three-element list (one two three).  `echo $"words` prints the same text, and $#words would be 1 in bash but 3 in rc -- a plan that *counts* the capture is wrong on rc though every command translated
