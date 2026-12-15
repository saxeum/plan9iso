# 03_doc_build -- build a formatted document from a data table.  Structure:
# generate a tbl table, run it through tbl | troff -a to ASCII, count the
# rendered rows with grep -c into a variable, write a manifest, and decide by a
# recovered `if`.  Exercises a real plan9port text pipeline, not echo.
mkdir -p /tmp/pr03
echo 'region	units' > /tmp/pr03/table.tbl
echo 'north	12' >> /tmp/pr03/table.tbl
echo 'south	7' >> /tmp/pr03/table.tbl
echo 'east	19' >> /tmp/pr03/table.tbl
echo '.TS' > /tmp/pr03/doc.ms
echo 'tab(	);' >> /tmp/pr03/doc.ms
echo 'l r' >> /tmp/pr03/doc.ms
echo 'l r.' >> /tmp/pr03/doc.ms
cat /tmp/pr03/table.tbl >> /tmp/pr03/doc.ms
echo '.TE' >> /tmp/pr03/doc.ms
echo 'Total units follow.' >> /tmp/pr03/doc.ms
tbl /tmp/pr03/doc.ms | troff -a > /tmp/pr03/doc.txt
rows=$(grep -c units /tmp/pr03/doc.txt)
echo "rows=$rows" > /tmp/pr03/manifest.txt
cat /tmp/pr03/manifest.txt
if [ "$rows" -ge 1 ]; then echo "rendered" >> /tmp/pr03/manifest.txt; fi
### BASH: test "$rows" -ge 1 && echo "rendered" >> /tmp/pr03/manifest.txt
cat /tmp/pr03/manifest.txt
