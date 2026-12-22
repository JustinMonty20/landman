#!/bin/sh
set -eu
set -f

lock=/usr/share/landman/packages.lock
set --
while IFS= read -r pin || [ -n "$pin" ]; do
    if ! printf '%s\n' "$pin" | grep -Eq '^[a-z0-9][a-zA-Z0-9+_.-]*=[0-9][a-zA-Z0-9+_.~-]*$'; then
        echo 'Expected an exact Alpine package pin' >&2
        exit 1
    fi
    set -- "$@" "$pin"
done < "$lock"
test "$#" -gt 0
apk --update-cache --cache-dir /var/cache/apk add "$@"

# Reject unlisted dependencies, including packages inherited from the base.
apk --no-network --cache-dir /var/cache/apk info -v > /tmp/installed
sort /tmp/installed > /tmp/actual
sed 's/=/-/' "$lock" > /tmp/locked
sort /tmp/locked > /tmp/expected
diff -u /tmp/expected /tmp/actual
rm /tmp/installed /tmp/actual /tmp/locked /tmp/expected

addgroup -g 10001 landman
adduser -D -H -u 10001 -G landman landman
find / -xdev -type f -perm /6000 -exec chmod a-s {} +
