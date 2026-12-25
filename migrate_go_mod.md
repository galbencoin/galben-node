```bash
(
    set -euo pipefail

    export GOWORK=off

    temp=$(mktemp -d)
    trap 'rm -rf "$temp"' EXIT

    cp go.mod "$temp/go.mod"

    if [ -f go.sum ]; then
        cp go.sum "$temp/go.sum"
    fi

    mapfile -t modules < <(
        awk '$1 ~ /^galben.org\/node\/internal\// && $2 == "v0.0.0" {
            print $1
        }' go.mod
    )

    if [ "${#modules[@]}" -ne 29 ]; then
        echo "Expected 29 modules"
        exit 1
    fi

    mkdir "$temp/resolver"

    (
        cd "$temp/resolver"
        go mod init example.com/resolver
    )

    for module in "${modules[@]}"; do
        package="${module#galben.org/node/internal/}"
        repo="galben-${package//\//-}"
        remote="github.com/galbencoin/$repo"

        echo "Resolving $remote"

        version=$(
            cd "$temp/resolver"
            go list -m -f '{{.Version}}' "$remote@main"
        )

        echo "$repo => $version"

        go mod edit \
            -replace="$module=$remote@$version" \
            "$temp/go.mod"
    done

    (
        cd "$temp"

        go mod edit -fmt
        go mod download
        go build -mod=mod "${modules[@]}"
        go mod verify
    )

    cp "$temp/go.mod" go.mod
    cp "$temp/go.sum" go.sum

    echo "All 29 remote modules configured successfully."
)
```

Check

```bash
cd ~/dev/galben/galben-node

GOWORK=off go list -m all | grep galbencoin
```