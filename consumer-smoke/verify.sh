#!/usr/bin/env bash
set -euo pipefail

if (( $# != 1 )); then
    printf 'Usage: %s /path/to/IssoraCore-Java\n' "$0" >&2
    exit 2
fi

root=$(cd "$(dirname "$0")/.." && pwd)
java=$(cd "$1" && pwd)
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT

if [[ ! -f "$java/consumer-smoke/pom.xml" ]]; then
    printf 'The Java checkout must include the IssoraCore consumer-smoke project.\n' >&2
    exit 2
fi

mkdir -p "$temp/java/consumer-smoke"
cp -R "$java/pom.xml" "$java/src" "$temp/java/"
cp -R "$java/consumer-smoke/pom.xml" "$java/consumer-smoke/src" "$temp/java/consumer-smoke/"
cp "$root/consumer-smoke/reference/GoParityTest.java" \
   "$temp/java/consumer-smoke/src/test/java/com/issora/core/test/"

maven=(mvn -B -ntp "-Dmaven.repo.local=${ISSORA_MAVEN_REPOSITORY:-$temp/m2}")
if [[ ${ISSORA_MAVEN_OFFLINE:-0} == 1 ]]; then
    maven+=(-o)
fi

export GOTOOLCHAIN=local GOPROXY=off GOWORK=off
cd "$root"
mkdir -p "$temp/dto-go" "$temp/dto-java"
ISSORA_DTO_GO="$temp/dto-go" go test -count=1 -run "^TestDTOExchange$" ./model
"${maven[@]}" -f "$temp/java/pom.xml" -Dtest=FieldParserUtilsTest,GeoUtilsTest install
"${maven[@]}" -f "$temp/java/consumer-smoke/pom.xml" -Dtest=GoParityTest \
    "-Dissora.dto.fixtures=$root/model/testdata" "-Dissora.dto.go=$temp/dto-go" \
    "-Dissora.dto.java=$temp/dto-java" \
    "-Dissora.parity.output=$temp/java-responses.json" test

go test ./...
ISSORA_DTO_JAVA="$temp/dto-java" go test -race -count=1 ./...
go vet ./...
deps=$(go list -buildvcs=false -deps -test -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./...)
while IFS= read -r dep; do
    case "$dep" in
        ''|github.com/davidillanis/issora-core/*) ;;
        *) printf 'Unexpected non-standard dependency: %s\n' "$dep" >&2; exit 1 ;;
    esac
done <<< "$deps"

cd "$root/consumer-smoke"
ISSORA_JAVA_RESPONSES="$temp/java-responses.json" go test -count=1 -race -v ./...
