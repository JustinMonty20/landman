#!/bin/sh
# The test sets TMPDIR for the Go parent, not for this browser process.
profile=
for arg do
    case "$arg" in
        --user-data-dir=*) profile=${arg#*=} ;;
    esac
done
[ -d "$profile" ] || exit 2
{
    printf '%s\n' "$@"
    if [ -r "/proc/$$/environ" ]; then
        printf 'environ-checked proc\n'
        tr '\0' '\n' < "/proc/$$/environ" | while IFS= read -r envline || [ -n "$envline" ]; do
            [ -n "$envline" ] && printf 'inherited %s\n' "$envline"
        done
    else
        printf 'environ-checked export\n'
        export -p | while IFS= read -r line; do
            case "$line" in
                'export OLDPWD'|'export OLDPWD='*|'export PWD'|'export PWD='*|'export SHLVL'|'export SHLVL='*) ;;
                *) [ -n "$line" ] && printf 'inherited %s\n' "$line" ;;
            esac
        done
    fi
} > "$profile/../browser-arguments"
exit 1
