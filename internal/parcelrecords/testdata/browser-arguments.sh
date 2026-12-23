#!/bin/sh
# The test sets TMPDIR for the Go parent, not for this browser process.
profile=
for arg do
    case "$arg" in
        --user-data-dir=*) profile=${arg#*=} ;;
    esac
done
[ -d "$profile" ] || exit 2
printf '%s\n' "$@" \
    "${DATABASE_URL+inherited DATABASE_URL}" \
    "${AWS_SECRET_ACCESS_KEY+inherited AWS_SECRET_ACCESS_KEY}" \
    "${HTTP_PROXY+inherited HTTP_PROXY}" \
    "${TEST_UNKNOWN_BROWSER_ENV+inherited TEST_UNKNOWN_BROWSER_ENV}" > "$profile/../browser-arguments"
exit 1
