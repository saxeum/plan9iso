# level 4 -- composition at scale.
#
# Levels 1-3 tested the TRANSLATOR against programs, one program at a time.
# This tests what isolation cannot: N programs that are each CORRECT ALONE,
# assembled into one rc script and run as a batch.  The batch has properties no
# single unit has:
#
#   - shared names: units that both use `n` collide in one rc process, where
#     separate bash runs would not;
#   - shared temp files: one unit's output is another's input by accident;
#   - order: a unit that reads a file may run before the unit that writes it.
#
# Each unit writes its own assertion file; the final unit folds them.  A unit is
# "correct alone" if its assertion holds when the unit runs by itself.

# @@unit make_inputs
mkdir -p /tmp/l4
echo 'b 2' > /tmp/l4/in.txt
echo 'a 3' >> /tmp/l4/in.txt
echo 'c 1' >> /tmp/l4/in.txt
n=$(wc -l < /tmp/l4/in.txt)
echo "inputs=$n" > /tmp/l4/assert_make.txt

# @@unit sort_writes
sort /tmp/l4/in.txt > /tmp/l4/sorted.txt
n=$(wc -l < /tmp/l4/sorted.txt)
echo "sorted=$n" > /tmp/l4/assert_sort.txt

# @@unit count_reads
n=$(wc -l < /tmp/l4/in.txt)
echo "counted=$n" > /tmp/l4/assert_count.txt

# @@unit final_summary
total=$(cat /tmp/l4/assert_make.txt /tmp/l4/assert_sort.txt /tmp/l4/assert_count.txt | wc -l)
echo "units=3" > /tmp/l4/assert_final.txt
echo "total=$total" >> /tmp/l4/assert_final.txt
cat /tmp/l4/assert_make.txt /tmp/l4/assert_sort.txt /tmp/l4/assert_count.txt /tmp/l4/assert_final.txt
