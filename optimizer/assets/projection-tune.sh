#!/system/bin/sh
# projection optimizer - runtime tuning executed once after boot (root, from init)
# Focus-motor driver polls in a kernel thread; give it the lowest priority so it never steals UI time.
for p in $(pgrep -x motor_run); do renice -n 19 -p "$p" 2>/dev/null; done
# Vendor ad flag off
setprop persist.sys.txcz.adopen1 0
exit 0
