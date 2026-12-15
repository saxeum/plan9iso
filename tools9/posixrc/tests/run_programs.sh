#!/bin/bash
# run_programs.sh -- drive every complex program in programs/ through posixrc,
# assemble the rc, run it on the target, and total the four axes.
#
#   ./tests/run_programs.sh [program.bash ...]     # default: programs/*.bash
#
# Emits one transcript per program (run_program.sh) and a corpus scorecard.
# Env is passed through to run_program.sh (RC=host to run on plan9port rc,
# REV9CTL for the guest channel).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
progs=${*:-"$here"/../programs/*.bash}
log=${LOG:-/tmp/programs.log}
: > "$log"

tot_ref=0; tot_rec=0; tot_byp=0; tot_cons=0; tot_ran=0; tot_div=0; n=0; tot_cons_list=""
declare -A consseen

for p in $progs; do
	n=$((n+1))
	out=$("$here/run_program.sh" "$p" 2>&1)
	printf '%s\n' "$out" | tee -a "$log"
	ran=$(printf '%s' "$out" | sed -n 's/^axis1 ran-correctly : //p')
	ref=$(printf '%s' "$out" | sed -n 's/^axis2 refusals      : \([0-9]*\).*/\1/p')
	rec=$(printf '%s' "$out" | sed -n 's/^axis2 refusals      : [0-9]* (recovered \([0-9]*\)).*/\1/p')
	byp=$(printf '%s' "$out" | sed -n 's/^axis4 translator bypasses (native rc): //p')
	div=$(printf '%s' "$out" | sed -n 's/^axis5 plan-divergences (right fibers, wrong base): \([0-9]*\).*/\1/p')
	cl=$(printf '%s' "$out" | sed -n 's/^axis3 constructs    : [0-9]* distinct: //p')
	[ "$ran" = PASS ] && tot_ran=$((tot_ran+1))
	tot_ref=$((tot_ref+ref)); tot_rec=$((tot_rec+rec)); tot_byp=$((tot_byp+byp)); tot_div=$((tot_div+div))
	for c in $cl; do
		case " $tot_cons_list " in
		*" $c "*) ;;
		*) tot_cons_list="$tot_cons_list $c"; tot_cons=$((tot_cons+1));;
		esac
	done
done

echo
echo "==============================================================================="
echo "corpus scorecard: $n programs"
echo "  axis1 programs that ran correctly : $tot_ran / $n"
echo "  axis2 refusals / recovered        : $tot_ref / $tot_rec"
echo "  axis3 distinct constructs crossed : $tot_cons"
echo "         $tot_cons_list"
echo "  axis4 translator bypasses (native rc): $tot_byp"
echo "  axis5 plan-divergences (right fibers, wrong base): $tot_div"
