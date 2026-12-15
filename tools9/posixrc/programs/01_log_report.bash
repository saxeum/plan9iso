# 01_log_report -- log triage with plan9port/Plan9 tools (guest-portable:
# no printf/cut/head on 9front).  Structure: mkdir, redirection, grep -c,
# command substitution, quoted echo, a multi-stage pipeline to a file, a
# count-based decision, and a final verification read.
mkdir -p /tmp/pr01
echo 'INFO start' > /tmp/pr01/app.log
echo 'ERROR disk full' >> /tmp/pr01/app.log
echo 'WARN retry' >> /tmp/pr01/app.log
echo 'ERROR timeout' >> /tmp/pr01/app.log
echo 'INFO done' >> /tmp/pr01/app.log
echo 'WARN slow' >> /tmp/pr01/app.log
n=$(grep -c ERROR /tmp/pr01/app.log)
echo "errors=$n" > /tmp/pr01/report.txt
awk '{print $1}' /tmp/pr01/app.log | sort | uniq -c | sort -rn | tee /tmp/pr01/levels.txt
cat /tmp/pr01/report.txt
if [ "$n" -gt 0 ]; then echo "ALERT" >> /tmp/pr01/report.txt; fi
### BASH: test "$n" -gt 0 && echo "ALERT" >> /tmp/pr01/report.txt
cat /tmp/pr01/report.txt
