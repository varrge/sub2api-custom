#!/bin/bash
# The Apple container fixture calls two macOS utilities. Translate only the
# forms used by the fixture; read permissions and inspect output for real.
stat() {
    if [[ $# == 3 && $1 == -f ]]; then
        case "$2" in
            %Lp) command stat -c '%a' -- "$3"; return ;;
            %u) command stat -c '%u' -- "$3"; return ;;
        esac
    fi
    command stat "$@"
}

plutil() {
    [[ $# == 6 && $1 == -extract && $4 == -o && $5 == - && $6 == - ]] || return 1
    python3 -c '
import json, sys
value = json.load(sys.stdin)
for key in sys.argv[1].split("."):
    value = value[int(key)] if isinstance(value, list) else value[key]
if sys.argv[2] == "json":
    print(json.dumps(value))
elif sys.argv[2] == "raw" and isinstance(value, str):
    print(value)
else:
    sys.exit(1)
' "$2" "$3"
}

export -f stat plutil
exec /bin/bash deploy/tests/apple-container-test.sh
